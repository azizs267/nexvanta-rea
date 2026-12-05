package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func hasSecurityRecommendation(r SecurityKnowledgeReport,code string) bool {
	for _,v:=range r.Recommendations { if v.Code==code { return true } }
	return false
}

func TestSecurityKnowledgeCurrentEvidence(t *testing.T) {
	n:=time.Now().UTC()
	s,_:=reassessmentFixture(t,n)
	v:=s.SecurityIncidents[0]
	r:=makeSecurityKnowledge(s,v,n)
	if !hasSecurityRecommendation(r,"collect_fresh_inventory") || !hasSecurityRecommendation(r,"keep_incident_open") || len(r.References)<3 || len(r.PreviousAttempts)!=0 { t.Fatal(r) }
	id:=v.Workflow.Reassessment.DeviceIDs[0]
	d:=s.Devices[id]
	in:=SoftwareSnapshot{DeviceID:id,Source:sourceFixture,CollectedAt:n.Add(time.Minute),Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","1.2.4"}}}
	d.Software=&StoredSoftware{in,in.CollectedAt}
	s.Devices[id]=d
	r=makeSecurityKnowledge(s,v,n.Add(2*time.Minute))
	if !hasSecurityRecommendation(r,"resume_investigation") || r.Current.Verified { t.Fatal(r) }
	in.Software=[]SoftwareTuple{{"Demo ERP","Demo Systems","9.0"}}
	d.Software=&StoredSoftware{in,in.CollectedAt}
	s.Devices[id]=d
	r=makeSecurityKnowledge(s,v,n.Add(2*time.Minute))
	if !hasSecurityRecommendation(r,"independent_verification") || r.Current.Verified || !hasSecurityRecommendation(r,"keep_incident_open") { t.Fatal(r) }
}

func TestSecurityKnowledgeHistoricalOutcome(t *testing.T) {
	n:=time.Now().UTC()
	s,id:=reassessmentFixture(t,n)
	old:=s
	s,_,code:=applySecurityWorkflow(s,id,SecurityWorkflowRequest{4,"resume_investigation","",""},n.Add(time.Second))
	if code!=200 { t.Fatal(code) }
	v:=s.SecurityIncidents[0]
	r:=makeSecurityKnowledge(s,v,n.Add(2*time.Second))
	if len(r.PreviousAttempts)!=1 || r.PreviousAttempts[0].Status!="inconclusive_coverage" || r.PreviousAttempts[0].Verified || v.Workflow.Reassessment!=nil || !hasSecurityRecommendation(r,"review_prior_attempts") || old.SecurityIncidents[0].Workflow.Reassessment==nil { t.Fatal(r) }
	if r.PreviousAttempts[0].ActionRevision!=4 || r.PreviousAttempts[0].Disposition!="patch_attempt_reported" { t.Fatal(r) }
	r=makeSecurityKnowledge(s,v,n.Add(25*time.Hour))
	if len(r.PreviousAttempts)!=1 || len(r.References)!=0 || !hasSecurityRecommendation(r,"review_mapping") || !hasSecurityRecommendation(r,"review_risk_metadata") { t.Fatal(r) }
}

func TestSecurityKnowledgeSourceAndLegacy(t *testing.T) {
	n:=time.Now().UTC()
	s,id:=reassessmentFixture(t,n)
	other:=exposureFixture(t,n,advisoryCurated)
	s.AdvisoryCatalogs[advisoryCurated]=other.AdvisoryCatalogs[advisoryCurated]
	m:=other.AdvisoryMappings[advisoryCurated]
	m.Mappings[0].EvidenceURL="https://example.invalid/other-source"
	s.AdvisoryMappings[advisoryCurated]=m
	v:=s.SecurityIncidents[0]
	r:=makeSecurityKnowledge(s,v,n)
	for _,ref:=range r.References { if ref.URL=="" || strings.Contains(ref.URL,"other-source") { t.Fatal(ref) } }
	s,_,code:=applySecurityWorkflow(s,id,SecurityWorkflowRequest{4,"resume_investigation","",""},n.Add(time.Second))
	if code!=200 { t.Fatal(code) }
	v=s.SecurityIncidents[0]
	v.Workflow.History[4].Outcome=nil
	r=makeSecurityKnowledge(s,v,n.Add(2*time.Second))
	if len(r.PreviousAttempts)!=0 { t.Fatal(r) }
	delete(s.AdvisoryMappings,sourceFixture)
	r=makeSecurityKnowledge(s,v,n.Add(2*time.Second))
	for _,ref:=range r.References { if ref.Kind=="mapping_review_assertion" { t.Fatal(ref) } }
	if !hasSecurityRecommendation(r,"review_mapping") { t.Fatal(r) }
}

func TestSecurityKnowledgeAuthenticatedPersistence(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	s,id:=reassessmentFixture(t,n)
	s,_,code:=applySecurityWorkflow(s,id,SecurityWorkflowRequest{4,"resume_investigation","",""},n)
	if code!=200 { t.Fatal(code) }
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.SecurityIncidents=s.SecurityIncidents
	next.AdvisoryCatalogs=s.AdvisoryCatalogs
	next.AdvisoryMappings=s.AdvisoryMappings
	next.AdvisoryRisk=s.AdvisoryRisk
	next.Devices=s.Devices
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	url:=server.URL+"/lab/security-incidents/"+id+"/knowledge"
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
	var r SecurityKnowledgeReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || r.IncidentID!=id || len(r.PreviousAttempts)!=1 || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,r) }
	b,e:=json.Marshal(r)
	if e!=nil || strings.Contains(string(b),"device_ids") { t.Fatal(string(b),e) }
	st,e:=loadStore(dir)
	if e!=nil || st.s.SecurityIncidents[0].Workflow.History[4].Outcome==nil { t.Fatal(e) }
}
