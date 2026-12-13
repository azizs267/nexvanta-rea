package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func knowledgeFixture(t *testing.T,n time.Time)(State,string,string) {
	t.Helper()
	s,id,task:=maintenanceFixture(t,n)
	for _,in:=range []MaintenanceRequest{{0,"assign","team-1",""},{1,"start","",""},{2,"record_action","","maintenance_attempt_reported"}} {
		var code int
		s,_,code=applyMaintenance(s,id,task,in,n)
		if code!=200 {t.Fatal(code)}
	}
	return s,id,task
}
func knowledgeRow(r EndpointKnowledgeReport,rule string) DiagnosticKnowledgeTask {
	for _,v:=range r.Tasks {if v.Rule==rule {return v}}
	return DiagnosticKnowledgeTask{}
}
func TestEndpointKnowledgeAttemptsAndLaterSignal(t *testing.T) {
	n:=time.Now().UTC()
	s,id,task:=knowledgeFixture(t,n)
	d:=s.Devices[id]
	now:=n.Add(12*time.Minute)
	d.Performance=earlyWarningFixture(now,id).Performance
	for i:=range d.Performance.Snapshot.Samples {d.Performance.Snapshot.Samples[i].CPU=1000}
	s.Devices[id]=d
	s,_,code:=applyMaintenance(s,id,task,MaintenanceRequest{3,"resume","",""},now)
	if code!=200 {t.Fatal(code)}
	d=s.Devices[id]
	d.Performance=earlyWarningFixture(now.Add(time.Minute),id).Performance
	s.Devices[id]=d
	r:=makeEndpointKnowledge(s,id,now.Add(time.Minute))
	v:=knowledgeRow(r,"EW-CPU")
	if len(v.Attempts)!=1 || v.Attempts[0].Outcome!="no_current_signal_unverified" || v.Attempts[0].Verified || !v.SignalAfterNoSignal || !v.CurrentSignal {t.Fatal(v)}
	if v.Feedback==nil||v.Feedback.Reviewed!=1||v.Feedback.Status!="review_available"||len(v.Feedback.Checks)!=1||v.Feedback.Checks[0].Kind!="later_signal_after_quiet"||v.Feedback.Checks[0].Revision!=3{t.Fatal(v.Feedback)}
	d=s.Devices[id];d.MaintenanceTasks=append(append([]MaintenanceTask{},d.MaintenanceTasks...),d.MaintenanceTasks[0]);s.Devices[id]=d
	if v=knowledgeRow(makeEndpointKnowledge(s,id,now.Add(time.Minute)),"EW-CPU");v.Feedback!=nil{t.Fatal("duplicate scope feedback",v.Feedback)}
}
func TestEndpointKnowledgePeersAndHistoryValidation(t *testing.T) {
	n:=time.Now().UTC()
	s,id,_:=knowledgeFixture(t,n)
	p,pid,task:=knowledgeFixture(t,n)
	d:=p.Devices[pid]
	now:=n.Add(12*time.Minute)
	d.Performance=earlyWarningFixture(now,pid).Performance
	p.Devices[pid]=d
	p,_,code:=applyMaintenance(p,pid,task,MaintenanceRequest{3,"resume","",""},now)
	if code!=200 {t.Fatal(code)}
	s.Devices[pid]=p.Devices[pid]
	m:=earlyWarningFixture(now,uuid())
	m.Performance.Snapshot.Source=performanceWindows
	m=retainEarlyWarnings(m,"performance",now)
	s.Devices[m.ID]=m
	v:=knowledgeRow(makeEndpointKnowledge(s,id,now),"EW-CPU")
	if v.Peers==nil || v.Peers.Devices!=1 || v.Peers.Current!=1 || v.Peers.Persistent!=1 || len(v.Peers.Sample)!=1 {t.Fatal(v)}
	d=s.Devices[pid];d.MaintenanceTasks[0].History[3].Outcome="verified_fix";s.Devices[pid]=d
	v=knowledgeRow(makeEndpointKnowledge(s,id,now),"EW-CPU")
	if v.Peers==nil || v.Peers.Devices!=0 {t.Fatal(v)}
	d=s.Devices[id];d.MaintenanceTasks[0].History[0].Actor="unknown";s.Devices[id]=d
	v=knowledgeRow(makeEndpointKnowledge(s,id,now),"EW-CPU")
	if v.HistoryStatus!="invalid_history" || len(v.Attempts)!=0 || v.Peers!=nil || v.Feedback!=nil {t.Fatal(v)}
}
func TestEndpointKnowledgePeerGuard(t *testing.T) {
	n:=time.Now().UTC()
	s,id,_:=knowledgeFixture(t,n)
	for i:=0;i<=fleetMaxDevices;i++ {k:=uuid();s.Devices[k]=Device{ID:k}}
	r:=makeEndpointKnowledge(s,id,n)
	if r.PeerStatus!="scan_limit_exceeded" || len(r.Tasks)!=4 || knowledgeRow(r,"EW-CPU").Peers!=nil {t.Fatal(r)}
}
func TestEndpointKnowledgeAuthorizedAPI(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,out.DeviceID)
	status(t,dc,srv.URL+"/lab/agent/performance","",j(t,d.Performance.Snapshot),200)
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	for _,path:=range []string{"/lab/endpoint-knowledge/","/lab/endpoint-knowledge-report/"} {
		url:=srv.URL+path+out.DeviceID
		resp,e:=c.Get(url)
		if e!=nil {t.Fatal(e)}
		resp.Body.Close()
		if resp.StatusCode!=401 {t.Fatal(resp.StatusCode)}
		req,e:=http.NewRequest("GET",url,nil)
		if e!=nil {t.Fatal(e)}
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil {t.Fatal(e)}
		if resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" {t.Fatal(resp.StatusCode)}
		if path=="/lab/endpoint-knowledge/" {
			var r EndpointKnowledgeReport
			if json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Tasks)!=2 || r.Diagnostics.RootCause!="unknown" {t.Fatal(r)}
		}
		resp.Body.Close()
	}
}
