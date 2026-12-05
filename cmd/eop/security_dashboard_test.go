package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSecurityDashboardSourceAndCounts(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	d:=exposureDevice(n,"synthetic","1.2.3")
	s.Devices[d.ID]=d
	d=exposureDevice(n,"native","1.2.4")
	s.Devices[d.ID]=d
	s.Notifications=append(s.Notifications,Notification{Rule:securitySLARule,Source:sourceFixture,Status:"failed"},Notification{Rule:securityIncidentRule,Source:advisoryCurated,Status:"delivered"})
	r:=makeSecurityDashboard(s,n)
	if len(r.Sources)!=2 || r.Coverage.Eligible!=3 { t.Fatal(r) }
	a,b:=r.Sources[0],r.Sources[1]
	if a.Source!=advisoryCurated || a.AssessmentAvailable || a.Unassessed!=1 || a.ReceiverAccepted!=1 || a.Open!=0 { t.Fatal(a) }
	if b.Source!=sourceFixture || !b.AssessmentAvailable || b.Assessed!=2 || b.MatchingDevices!=2 || len(b.Priorities)!=2 || b.Open!=1 || b.Unacknowledged!=1 || b.Supported!=1 || b.Failed!=1 || b.Pending!=1 { t.Fatal(b) }
	if b.Urgent+b.Elevated+b.Standard+b.EvidenceReview!=len(b.Priorities) || len(b.Recommendations)==0 { t.Fatal(b) }
}

func TestSecurityDashboardReassessmentAndSLA(t *testing.T) {
	n:=time.Now().UTC()
	s,_:=reassessmentFixture(t,n)
	s.SecurityIncidents[0].Severity="high"
	b:=makeSecurityDashboard(s,n).Sources[1]
	if b.AwaitingReassessment!=1 || b.ReassessmentInconclusive!=1 || b.ReassessmentNoMatch!=0 { t.Fatal(b) }
	id:=s.SecurityIncidents[0].Workflow.Reassessment.DeviceIDs[0]
	d:=s.Devices[id]
	in:=SoftwareSnapshot{DeviceID:id,Source:sourceFixture,CollectedAt:n.Add(time.Minute),Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","9.0"}}}
	d.Software=&StoredSoftware{in,in.CollectedAt}
	s.Devices[id]=d
	b=makeSecurityDashboard(s,n.Add(2*time.Minute)).Sources[1]
	if b.ReassessmentNoMatch!=1 || b.Open!=1 || b.Supported!=0 { t.Fatal(b) }
	b=makeSecurityDashboard(s,n.Add(25*time.Hour)).Sources[1]
	if b.SLAOverdue!=1 || b.SLAUnqueued!=1 || b.ReassessmentInconclusive!=1 || b.Open!=1 { t.Fatal(b) }
}

func TestSecurityDashboardScanGuard(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	for i:=0;i<=fleetMaxDevices;i++ { id:=uuid();s.Devices[id]=Device{ID:id} }
	r:=makeSecurityDashboard(s,n)
	if r.AssessmentStatus!="scan_limit_exceeded" || len(r.Sources)!=2 || r.Sources[1].Open!=1 || r.Sources[1].AssessmentAvailable || r.Sources[1].Supported!=0 || r.Coverage.Registered<=fleetMaxDevices { t.Fatal(r) }
}

func TestSecurityDashboardAuthenticatedReports(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	s,_:=reassessmentFixture(t,n)
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.SecurityIncidents=s.SecurityIncidents
	next.Devices=s.Devices
	next.AdvisoryCatalogs=s.AdvisoryCatalogs
	next.AdvisoryMappings=s.AdvisoryMappings
	next.AdvisoryRisk=s.AdvisoryRisk
	next.Notifications=s.Notifications
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	for _,path:=range []string{"/lab/security-dashboard","/lab/security-dashboard-report"} {
		resp,e:=c.Get(server.URL+path)
		if e!=nil { t.Fatal(e) }
		resp.Body.Close()
		if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
		req,e:=http.NewRequest("GET",server.URL+path,nil)
		if e!=nil { t.Fatal(e) }
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil { t.Fatal(e) }
		if resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" { resp.Body.Close();t.Fatal(resp.StatusCode) }
		if strings.HasSuffix(path,"-report") {
			if !strings.Contains(resp.Header.Get("Content-Type"),"text/html") { t.Fatal(resp.Header) }
		} else {
			var r SecurityDashboardReport
			if json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Sources)!=2 || r.Sources[1].AwaitingReassessment!=1 { t.Fatal(r) }
			b,e:=json.Marshal(r)
			if e!=nil || strings.Contains(string(b),"device_ids") { t.Fatal(string(b),e) }
		}
		resp.Body.Close()
	}
}
