package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func findDiagnosticHypothesis(r DiagnosticHypothesisReport,code,source string)(UnifiedDiagnosticHypothesis,bool) {
	for _,h:=range r.Hypotheses { if h.Code==code && h.SourceClass==source { return h,true } }
	return UnifiedDiagnosticHypothesis{},false
}

func TestDiagnosticHypothesisCounterEvidence(t *testing.T) {
	n:=time.Now().UTC()
	id:=uuid()
	s,a:=changeInputs(id,n)
	r:=diagnosticHypothesesFromReport(makeUnifiedDiagnostics(Device{ID:id,Reliability:s,Application:a},n))
	h,ok:=findDiagnosticHypothesis(r,"update_regression_review","synthetic")
	if !ok || len(h.CounterEvidence)==0 || r.RootCause!="unknown" || h.EvidenceStrength!="temporal_context" { t.Fatal(r) }
	for _,i:=range h.CounterEvidence { if len(r.Findings[i].EarlierApplicationRecords)==0 { t.Fatal(h) } }
	if h,ok=findDiagnosticHypothesis(r,"application_fault_review","synthetic");!ok || h.ReviewPriority!="first_review" { t.Fatal(r) }
}

func TestDiagnosticHypothesisSourceIsolation(t *testing.T) {
	u:=UnifiedDiagnosticReport{Status:"review_findings",Findings:[]UnifiedDiagnosticFinding{
		{Code:"bugcheck_markers",SourceClass:"native"},
		{Code:"driver_registration_difference",SourceClass:"synthetic"},
		{Code:"software_registration_difference",SourceClass:"native"},
		{Code:"repeated_application_signature",SourceClass:"synthetic"},
		{Code:"unclean_restart_markers",SourceClass:"synthetic"},
	}}
	r:=diagnosticHypothesesFromReport(u)
	if _,ok:=findDiagnosticHypothesis(r,"driver_regression_review","synthetic");!ok { t.Fatal(r) }
	if _,ok:=findDiagnosticHypothesis(r,"application_compatibility_review","native");ok { t.Fatal(r) }
	h,ok:=findDiagnosticHypothesis(r,"unclean_shutdown_power_or_reset_review","synthetic")
	if !ok || len(h.CounterEvidence)!=0 { t.Fatal(r) }
	for _,h:=range r.Hypotheses {
		for _,i:=range append(append([]int{},h.Supporting...),h.CounterEvidence...) { if r.Findings[i].SourceClass!=h.SourceClass { t.Fatal(h) } }
	}
}

func TestDiagnosticHypothesisQualityAndAlternative(t *testing.T) {
	n:=time.Now().UTC()
	id:=uuid()
	b:=n.Add(-10*time.Minute)
	code:=uint32(159)
	e:=unclean(2,b);e.Bugcheck=&code
	s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,b),e},false},n}
	d:=Device{ID:id,Reliability:s}
	r:=diagnosticHypothesesFromReport(makeUnifiedDiagnostics(d,n))
	h,ok:=findDiagnosticHypothesis(r,"unclean_shutdown_power_or_reset_review","synthetic")
	if !ok || len(h.CounterEvidence)!=1 || len(r.Findings[h.CounterEvidence[0]].SystemRecords)!=1 { t.Fatal(r) }
	s.Snapshot.Truncated=true
	r=diagnosticHypothesesFromReport(makeUnifiedDiagnostics(d,n))
	if len(r.Hypotheses)!=0 || r.Status!="evidence_unavailable" { t.Fatal(r) }
	d.Disabled=true
	r=diagnosticHypothesesFromReport(makeUnifiedDiagnostics(d,n))
	if r.Status!="device_disabled" || len(r.Hypotheses)!=0 { t.Fatal(r) }
}

func TestDiagnosticHypothesesAuthorizedAPI(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	s,a:=changeInputs(out.DeviceID,n)
	status(t,dc,srv.URL+"/lab/agent/reliability","",j(t,s.Snapshot),200)
	status(t,dc,srv.URL+"/lab/agent/application","",j(t,a.Snapshot),200)
	url:=srv.URL+"/lab/diagnostic-hypotheses/"+out.DeviceID
	resp,e:=c.Get(url)
	if e!=nil { t.Fatal(e) }
	resp.Body.Close()
	if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	req,e:=http.NewRequest("GET",url,nil)
	if e!=nil { t.Fatal(e) }
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e=c.Do(req)
	if e!=nil { t.Fatal(e) }
	defer resp.Body.Close()
	var r DiagnosticHypothesisReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Hypotheses)==0 || r.RootCause!="unknown" || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,r) }
}
