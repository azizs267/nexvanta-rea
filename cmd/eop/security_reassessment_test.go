package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func reassessmentFixture(t *testing.T,n time.Time)(State,string) {
	t.Helper()
	s:=securityWorkflowFixture(t,n)
	id:=s.SecurityIncidents[0].ID
	for _,in:=range []SecurityWorkflowRequest{
		{0,"acknowledge","",""},{1,"assign","team-1",""},{2,"start_investigation","",""},{3,"record_action","","patch_attempt_reported"},
	} {
		var code int
		s,_,code=applySecurityWorkflow(s,id,in,n)
		if code!=200 { t.Fatal(code) }
	}
	return s,id
}

func TestSecurityReassessmentFreshnessAndNoMatch(t *testing.T) {
	n:=time.Now().UTC()
	s,_:=reassessmentFixture(t,n)
	v:=s.SecurityIncidents[0]
	b:=v.Workflow.Reassessment
	if b.Status!="captured" || b.MatchingDevices!=1 || len(b.DeviceIDs)!=1 { t.Fatal(b) }
	id:=b.DeviceIDs[0]
	r:=makeSecurityReassessment(s,v,n)
	if r.Status!="inconclusive_coverage" || r.AwaitingFresh!=1 || r.Verified { t.Fatal(r) }
	d:=s.Devices[id]
	in:=SoftwareSnapshot{DeviceID:id,Source:sourceFixture,CollectedAt:n.Add(time.Minute),Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","1.2.4"}}}
	d.Software=&StoredSoftware{in,in.CollectedAt}
	s.Devices[id]=d
	r=makeSecurityReassessment(s,v,n.Add(2*time.Minute))
	if r.Status!="potential_match_persists" || r.StillMatches!=1 || r.Reassessed!=1 || r.Verified { t.Fatal(r) }
	in.Software=[]SoftwareTuple{{"Demo ERP","Demo Systems","9.0"}}
	d.Software=&StoredSoftware{in,in.CollectedAt}
	s.Devices[id]=d
	r=makeSecurityReassessment(s,v,n.Add(2*time.Minute))
	if r.Status!="cohort_no_exact_match_unverified" || r.NoExactMatch!=1 || r.Verified || v.Status!="open" { t.Fatal(r) }
	r=makeSecurityReassessment(s,v,n.Add(25*time.Hour))
	if r.Status=="cohort_no_exact_match_unverified" || r.Verified { t.Fatal(r) }
}

func TestSecurityReassessmentCoverageAndRevision(t *testing.T) {
	n:=time.Now().UTC()
	s,_:=reassessmentFixture(t,n)
	v:=s.SecurityIncidents[0]
	id:=v.Workflow.Reassessment.DeviceIDs[0]
	d:=s.Devices[id]
	delete(s.Devices,id)
	r:=makeSecurityReassessment(s,v,n)
	if r.Status!="inconclusive_coverage" || r.Unavailable!=1 || r.Reassessed!=0 { t.Fatal(r) }
	d.Disabled=true
	s.Devices[id]=d
	if r=makeSecurityReassessment(s,v,n);r.Unavailable!=1 { t.Fatal(r) }
	m:=s.AdvisoryMappings[v.Source]
	m.Revision++
	s.AdvisoryMappings[v.Source]=m
	if r=makeSecurityReassessment(s,v,n);r.Status!="rule_revision_changed" || r.Verified { t.Fatal(r) }
	v.Workflow.Reassessment=nil
	if r=makeSecurityReassessment(s,v,n);r.Status!="baseline_unavailable" { t.Fatal(r) }
}

func TestSecurityReassessmentBoundAndSource(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	v:=s.SecurityIncidents[0]
	d:=exposureDevice(n,"native","1.2.4")
	s.Devices[d.ID]=d
	b:=captureSecurityReassessment(s,v,4,n)
	if b.MatchingDevices!=1 { t.Fatal(b) }
	for i:=0;i<securityReassessmentLimit;i++ {
		d:=exposureDevice(n,"synthetic","1.2.4")
		s.Devices[d.ID]=d
	}
	b=captureSecurityReassessment(s,v,4,n)
	if b.Status!="cohort_limit_exceeded" || b.MatchingDevices!=securityReassessmentLimit+1 || len(b.DeviceIDs)!=0 { t.Fatal(b) }
}

func TestSecurityReassessmentAPI(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	s,id:=reassessmentFixture(t,n)
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.SecurityIncidents=s.SecurityIncidents
	next.Devices=s.Devices
	next.AdvisoryCatalogs=s.AdvisoryCatalogs
	next.AdvisoryMappings=s.AdvisoryMappings
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	url:=server.URL+"/lab/security-incidents/"+id+"/reassessment"
	resp,e:=c.Get(url)
	if e!=nil { t.Fatal(e) }
	resp.Body.Close()
	if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
	req,e:=http.NewRequest("GET",url,nil)
	if e!=nil { t.Fatal(e) }
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e=c.Do(req)
	if e!=nil { t.Fatal(e) }
	defer resp.Body.Close()
	var r SecurityReassessmentReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || r.Cohort!=1 || r.Verified || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,r) }
	st,e:=loadStore(dir)
	if e!=nil || st.s.SecurityIncidents[0].Workflow.Reassessment.MatchingDevices!=1 { t.Fatal(e) }
}
