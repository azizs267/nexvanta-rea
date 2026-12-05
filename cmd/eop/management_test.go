package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestManagementCoveragePartition(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	d:=cohortDevice(n,"native","1",false)
	d.LastSeen=&n
	s.Devices[d.ID]=d
	e:=cohortDevice(n,"synthetic","1",true)
	future:=n.Add(time.Second)
	e.LastSeen=&future
	s.Devices[e.ID]=e
	f:=cohortDevice(n,"synthetic","1",false)
	f.Software.Snapshot.Complete=false
	f.Application.Snapshot.Truncated=true
	f.Inventory.Snapshot.DeviceID=uuid()
	s.Devices[f.ID]=f
	g:=cohortDevice(n,"native","1",false)
	g.Application.ReceivedAt=n.Add(-time.Hour)
	g.Application.Snapshot.CollectedAt=g.Application.ReceivedAt
	s.Devices[g.ID]=g
	h:=cohortDevice(n,"native","1",false)
	h.Disabled=true
	s.Devices[h.ID]=h
	r:=makeManagementReport(s,n)
	if r.Registered!=5 || r.Enabled!=4 || r.Disabled!=1 || r.HeartbeatRecent!=1 || r.HeartbeatStale!=1 || r.HeartbeatMissing!=2 || len(r.Coverage)!=6 { t.Fatal(r) }
	for _, c:=range r.Coverage {
		if c.Native+c.Synthetic+c.Missing+c.Stale+c.Invalid+c.Incomplete!=r.Enabled { t.Fatal(c) }
	}
	if r.Coverage[2].Native!=1 || r.Coverage[2].Synthetic!=1 || r.Coverage[2].Incomplete!=1 || r.Coverage[2].Stale!=1 || r.Coverage[3].Invalid!=1 || r.Coverage[5].Incomplete!=1 || r.Coverage[0].Missing!=4 { t.Fatal(r.Coverage) }
}

func TestManagementIncidentAndNotificationSeparation(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	for i:=0;i<3;i++ { addFleet(s.Devices,fleetDevice(n,sourceFixture,1)) }
	if err:=evaluateFleetIncidents(&s,n);err!=nil { t.Fatal(err) }
	d:=Device{ID:uuid(),Disabled:true,CapacityIncident:&CapacityIncident{Source:performanceWindows,Severity:"high",Status:"open"},CapacityIncidentHistory:[]CapacityIncident{{Source:performanceWindows,Status:"warning_cleared"}},DiagnosticIncidents:[]DiagnosticIncident{{Source:sourceWindows,Severity:"high",Status:"open"},{Source:sourceFixture,Status:"closed_unverified"},{Source:sourceFixture,Status:"awaiting_verification",Recovery:&RecoveryObservation{Status:"recurrence_observed"}}}}
	s.Devices[d.ID]=d
	s.Notifications=append(s.Notifications,Notification{Source:sourceWindows,Status:"delivered"},Notification{Source:sourceWindows,Status:"failed"},Notification{Source:"other",Status:"pending"})
	r:=makeManagementReport(s,n)
	a,b,c:=r.Counts[0],r.Counts[1],r.Counts[2]
	if a.Source!="native" || a.CapacityOpen!=1 || a.CapacityHigh!=1 || a.CapacityCleared!=1 || a.DiagnosticOpen!=1 || a.DiagnosticHigh!=1 || a.DisabledDeviceOpen!=2 || a.NotificationAccepted!=1 || a.NotificationFailed!=1 || b.FleetOpen!=1 || b.FleetSupported!=1 || b.ClosedUnverified!=1 || b.AwaitingVerification!=1 || b.Recurrence!=1 || b.NotificationPending!=1 || c.NotificationPending!=1 { t.Fatal(r.Counts) }
	r=makeManagementReport(s,n.Add(time.Hour))
	if r.Counts[1].FleetSupported!=0 || r.Counts[1].FleetOpen!=1 { t.Fatal(r.Counts) }
}

func TestManagementGuardAndEmpty(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{Devices:map[string]Device{}}
	r:=makeManagementReport(s,n)
	if r.Status!="observation_summary" || r.Registered!=0 || len(r.Coverage)!=6 || len(r.Counts)!=3 { t.Fatal(r) }
	for i:=0;i<=fleetMaxDevices;i++ { id:=uuid();s.Devices[id]=Device{ID:id} }
	r=makeManagementReport(s,n)
	if r.Status!="scan_limit_exceeded" || r.Registered!=fleetMaxDevices+1 || len(r.Coverage)!=0 || len(r.Counts)!=0 { t.Fatal(r) }
}

func TestManagementAuthenticatedJSONAndHTML(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	d:=cohortDevice(time.Now().UTC(),"synthetic","1",false)
	a.s.mu.Lock()
	a.s.s.Devices[d.ID]=d
	a.s.mu.Unlock()
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	for _, path:=range []string{"/lab/management","/lab/management-report"} {
		resp,e:=c.Get(server.URL+path)
		if e!=nil { t.Fatal(e) }
		resp.Body.Close()
		if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
		req,_:=http.NewRequest("GET",server.URL+path,nil)
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil { t.Fatal(e) }
		b,e:=io.ReadAll(resp.Body)
		resp.Body.Close()
		if e!=nil || resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" || strings.Contains(string(b),d.ID) || strings.Contains(string(b),cohortQ.Name) || strings.Contains(string(b),string(pw)) { t.Fatal(resp.StatusCode,string(b)) }
		if path=="/lab/management" {
			var r ManagementReport
			if json.Unmarshal(b,&r)!=nil || r.Registered!=1 || r.Coverage[2].Synthetic!=1 { t.Fatal(r) }
		} else if !strings.Contains(string(b),"Operational evidence summary") || !strings.Contains(resp.Header.Get("Content-Type"),"text/html") { t.Fatal(string(b)) }
	}
}
