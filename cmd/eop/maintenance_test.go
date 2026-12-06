package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func maintenanceFixture(t *testing.T,n time.Time)(State,string,string) {
	t.Helper()
	d:=earlyWarningFixture(n,uuid())
	for _,stream:=range []string{"performance","restart","application"} {d=retainEarlyWarnings(d,stream,n)}
	if len(d.MaintenanceTasks)!=4 {t.Fatal(d.MaintenanceTasks)}
	return State{Devices:map[string]Device{d.ID:d}},d.ID,d.MaintenanceTasks[0].ID
}

func TestMaintenanceProposalAndWorkflow(t *testing.T) {
	n:=time.Now().UTC()
	s,id,task:=maintenanceFixture(t,n)
	d:=s.Devices[id]
	for _,stream:=range []string{"performance","restart","application"} {d=retainEarlyWarnings(d,stream,n)}
	if len(d.MaintenanceTasks)!=4 || d.MaintenanceTasks[0].ID!=task {t.Fatal(d.MaintenanceTasks)}
	if _,_,code:=applyMaintenance(s,id,task,MaintenanceRequest{0,"start","",""},n);code!=409 {t.Fatal(code)}
	for i,in:=range []MaintenanceRequest{{0,"assign","team-1",""},{1,"start","",""},{2,"record_action","","maintenance_attempt_reported"},{3,"resume","",""}} {
		old:=s
		var v MaintenanceTask
		var code int
		s,v,code=applyMaintenance(s,id,task,in,n.Add(time.Duration(i+1)*time.Second))
		if code!=200 || v.Revision!=i+1 || old.Devices[id].MaintenanceTasks[0].Revision!=i {t.Fatal(code,v)}
	}
	v:=s.Devices[id].MaintenanceTasks[0]
	if v.Stage!="investigating" || v.ActionAt!=nil || v.History[3].Outcome!="awaiting_post_action_observation" {t.Fatal(v)}
}

func TestMaintenancePressureReassessment(t *testing.T) {
	n:=time.Now().UTC()
	s,id,task:=maintenanceFixture(t,n)
	for _,in:=range []MaintenanceRequest{{0,"assign","team-1",""},{1,"start","",""},{2,"record_action","","inspection_reported"}} {
		var code int
		s,_,code=applyMaintenance(s,id,task,in,n)
		if code!=200 {t.Fatal(code)}
	}
	d:=s.Devices[id]
	v:=d.MaintenanceTasks[0]
	now:=n.Add(12*time.Minute)
	fresh:=earlyWarningFixture(now,id)
	d.Performance=fresh.Performance
	signals,coverage,_:=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="signal_persists" {t.Fatal(out)}
	for i:=range d.Performance.Snapshot.Samples {d.Performance.Snapshot.Samples[i].CPU=1000;d.Performance.Snapshot.Samples[i].RAM=1000}
	signals,coverage,_=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="no_current_signal_unverified" {t.Fatal(out)}
	d.Performance.Snapshot.Source=performanceWindows
	signals,coverage,_=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="evidence_unavailable" {t.Fatal(out)}
}

func TestMaintenanceRecurrenceWindow(t *testing.T) {
	n:=time.Now().UTC()
	s,id,_:=maintenanceFixture(t,n)
	d:=s.Devices[id]
	var v MaintenanceTask
	for _,task:=range d.MaintenanceTasks {if task.Opening.Rule=="EW-APP" {v=task}}
	v.Stage="awaiting_reassessment";v.ActionAt=&n
	now:=n.Add(24*time.Hour)
	d.Application=earlyWarningFixture(now,id).Application
	signals,coverage,_:=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="awaiting_post_action_window" {t.Fatal(out)}
	now=n.Add(49*time.Hour)
	d.Application=earlyWarningFixture(now,id).Application
	signals,coverage,_=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="signal_persists" {t.Fatal(out)}
	d.Application.Snapshot.Truncated=true
	signals,coverage,_=earlyWarningSignals(d,now)
	if out:=maintenanceReassessment(d,v,signals,coverage,now);out!="evidence_unavailable" {t.Fatal(out)}
}

func TestMaintenancePersistenceAndAPI(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,out.DeviceID)
	status(t,dc,srv.URL+"/lab/agent/performance","",j(t,d.Performance.Snapshot),200)
	st,e:=loadStore(dir)
	if e!=nil || len(st.s.Devices[out.DeviceID].MaintenanceTasks)!=2 {t.Fatal(e)}
	task:=st.s.Devices[out.DeviceID].MaintenanceTasks[0]
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	url:=srv.URL+"/lab/maintenance-tasks/"+out.DeviceID+"/"+task.ID+"/workflow"
	for _,tc:=range []struct{auth,origin bool;code int}{{false,false,401},{true,true,403},{true,false,200},{true,false,409}} {
		req,e:=http.NewRequest("POST",url,strings.NewReader(`{"expected_revision":0,"action":"assign","assignee":"team-1","disposition":""}`))
		if e!=nil {t.Fatal(e)}
		req.Header.Set("Content-Type","application/json")
		if tc.auth {req.SetBasicAuth("lab-admin",string(pw))}
		if tc.origin {req.Header.Set("Origin","https://example.invalid")}
		resp,e:=c.Do(req)
		if e!=nil {t.Fatal(e)}
		resp.Body.Close()
		if resp.StatusCode!=tc.code {t.Fatal(resp.StatusCode,tc)}
	}
	st,e=loadStore(dir)
	if e!=nil || st.s.Devices[out.DeviceID].MaintenanceTasks[0].Stage!="assigned" {t.Fatal(e)}
	req,e:=http.NewRequest("GET",srv.URL+"/lab/maintenance-tasks/"+out.DeviceID,nil)
	if e!=nil {t.Fatal(e)}
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e:=c.Do(req)
	if e!=nil {t.Fatal(e)}
	defer resp.Body.Close()
	var r MaintenanceReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || r.Total!=2 || r.Assigned!=1 || r.Proposed!=1 {t.Fatal(r)}
}
