package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFleetProactiveDistinctAndSourceCounts(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	d:=earlyWarningFixture(n,uuid())
	d.Performance.Snapshot.Source=performanceWindows
	d=retainEarlyWarnings(d,"performance",n)
	d=retainEarlyWarnings(d,"restart",n)
	s.Devices[d.ID]=d
	h:=earlyWarningFixture(n.Add(-time.Hour),uuid())
	h=retainEarlyWarnings(h,"performance",n.Add(-time.Hour))
	s.Devices[h.ID]=h
	q:=Device{ID:uuid()};s.Devices[q.ID]=q
	disabled:=earlyWarningFixture(n,uuid());disabled.Disabled=true;s.Devices[disabled.ID]=disabled
	r:=makeFleetProactive(s,n)
	if r.Registered!=4 || r.Enabled!=3 || r.Disabled!=1 || r.Current!=1 || r.NoCurrent!=0 || r.Unavailable!=2 {t.Fatal(r)}
	if len(r.Sources)!=2 || r.Sources[0].Current!=1 || r.Sources[1].Current!=1 || r.Sources[0].HistoryRecords!=2 || r.Sources[1].HistoryRecords!=3 || r.Sources[1].HistoricalOnly!=1 {t.Fatal(r)}
	if r.Sources[0].Queue[0].Priority!="context_review" || r.Sources[1].Queue[0].Priority!="recurrence_review" {t.Fatal(r)}
	for _,v:=range r.Coverage {if v.Native+v.Synthetic+v.Missing+v.Stale+v.Invalid+v.Incomplete!=r.Enabled {t.Fatal(v)}}
}

func TestFleetProactiveLimitsAndPriority(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	for i:=0;i<fleetProactiveQueueLimit+3;i++ {
		d:=earlyWarningFixture(n,uuid())
		d.Reliability=nil;d.Application=nil
		if i==0 {for j:=range d.Performance.Snapshot.Samples {d.Performance.Snapshot.Samples[j].Disk=9600}}
		s.Devices[d.ID]=d
	}
	r:=makeFleetProactive(s,n)
	v:=r.Sources[1]
	if r.Current!=103 || v.Current!=103 || len(v.Queue)!=100 || v.Omitted!=3 || v.Queue[0].Priority!="capacity_threshold_review" {t.Fatal(r)}
	for _,g:=range v.Groups {
		if len(g.DeviceSample)>fleetProactiveSampleLimit {t.Fatal(g)}
		if g.Rule=="EW-CPU" && g.Devices!=103 {t.Fatal(g)}
	}
	b,_:=json.Marshal(r);c,_:=json.Marshal(makeFleetProactive(s,n))
	if string(b)!=string(c) {t.Fatal("non-deterministic report")}
}

func TestFleetProactiveCoverageAndGuard(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	d:=earlyWarningFixture(n,uuid())
	d.Performance=nil;d.Reliability=nil;d.Application.Snapshot.Events=[]ReliabilityEvent{}
	s.Devices[d.ID]=d
	s.Devices[uuid()]=Device{ID:uuid()}
	r:=makeFleetProactive(s,n)
	if r.Current!=0 || r.NoCurrent!=1 || r.Unavailable!=1 || r.InvalidIdentity!=1 {t.Fatal(r)}
	for i:=0;i<=fleetMaxDevices;i++ {id:=uuid();s.Devices[id]=Device{ID:id}}
	r=makeFleetProactive(s,n)
	if r.Status!="scan_limit_exceeded" || len(r.Sources)!=0 || len(r.Coverage)!=0 || r.Registered<=fleetMaxDevices {t.Fatal(r)}
}

func TestFleetProactiveAuthenticatedReport(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,out.DeviceID)
	status(t,dc,srv.URL+"/lab/agent/performance","",j(t,d.Performance.Snapshot),200)
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	for _,path:=range []string{"/lab/fleet-proactive","/lab/fleet-proactive-report"} {
		resp,e:=c.Get(srv.URL+path)
		if e!=nil {t.Fatal(e)}
		resp.Body.Close()
		if resp.StatusCode!=401 {t.Fatal(resp.StatusCode)}
		req,e:=http.NewRequest("GET",srv.URL+path,nil)
		if e!=nil {t.Fatal(e)}
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil {t.Fatal(e)}
		body,e:=io.ReadAll(resp.Body);resp.Body.Close()
		if e!=nil || resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" {t.Fatal(resp.StatusCode,e)}
		if strings.HasSuffix(path,"-report") {
			if !strings.Contains(string(body),"Fleet proactive review") || !strings.Contains(string(body),out.DeviceID) {t.Fatal(string(body))}
		} else {
			var r FleetProactiveReport
			if json.Unmarshal(body,&r)!=nil || r.Current!=1 || r.Sources[1].HistoryRecords!=2 {t.Fatal(string(body))}
		}
	}
}
