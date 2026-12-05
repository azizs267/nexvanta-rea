package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func securityWorkflowFixture(t *testing.T,n time.Time) State {
	t.Helper()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.4")
	s.Devices[d.ID]=d
	s,code:=applyAdvisoryRisk(s,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	if e:=evaluateSecurityIncidents(&s,n);e!=nil || len(s.SecurityIncidents)!=1 { t.Fatal(e,s.SecurityIncidents) }
	return s
}

func TestSecurityWorkflowTransitionsAndEvidence(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	id:=s.SecurityIncidents[0].ID
	original:=s.SecurityIncidents[0]
	if original.WorkflowState().Stage!="unacknowledged" { t.Fatal(original) }
	for i,in:=range []SecurityWorkflowRequest{
		{0,"acknowledge","",""},
		{1,"assign","team-42",""},
		{2,"start_investigation","",""},
		{3,"record_action","","patch_attempt_reported"},
		{4,"resume_investigation","",""},
		{5,"record_action","","investigation_inconclusive"},
	} {
		old:=s
		var out SecurityWorkflow
		var code int
		s,out,code=applySecurityWorkflow(s,id,in,n.Add(time.Duration(i+1)*time.Second))
		if code!=200 || out.Revision!=i+1 || len(out.History)!=i+1 || old.SecurityIncidents[0].WorkflowState().Revision!=i { t.Fatal(code,out) }
	}
	v:=s.SecurityIncidents[0]
	if v.WorkflowState().Stage!="awaiting_reassessment" || v.WorkflowState().Assignee!="team-42" || v.Status!="open" || v.Opening!=original.Opening || v.Severity!=original.Severity || len(s.Notifications)!=1 { t.Fatal(v) }
	if e:=evaluateSecurityIncidents(&s,n.Add(time.Minute));e!=nil || s.SecurityIncidents[0].WorkflowState().Revision!=6 { t.Fatal(e) }
	r:=makeSecurityIncidentReport(s,n.Add(25*time.Hour))
	if r.Incidents[0].Status!="open" || r.Incidents[0].WorkflowState().Stage!="awaiting_reassessment" { t.Fatal(r) }
}

func TestSecurityWorkflowRejectInvalidAndConflicting(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	id:=s.SecurityIncidents[0].ID
	for _,v:=range []struct{in SecurityWorkflowRequest;code int}{
		{SecurityWorkflowRequest{0,"assign","team-42",""},409},
		{SecurityWorkflowRequest{1,"acknowledge","",""},409},
		{SecurityWorkflowRequest{0,"acknowledge","extra",""},422},
		{SecurityWorkflowRequest{0,"assign","name@example.invalid",""},422},
		{SecurityWorkflowRequest{0,"close_verified","",""},422},
	} {
		out,_,code:=applySecurityWorkflow(s,id,v.in,n)
		if code!=v.code || out.SecurityIncidents[0].Workflow!=nil { t.Fatal(v,code) }
	}
	if _,_,code:=applySecurityWorkflow(s,uuid(),SecurityWorkflowRequest{0,"acknowledge","",""},n);code!=404 { t.Fatal(code) }
	if _,_,code:=applySecurityWorkflow(s,id,SecurityWorkflowRequest{0,"acknowledge","",""},n.Add(-time.Second));code!=409 { t.Fatal(code) }
}

func TestSecurityWorkflowCap(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	id:=s.SecurityIncidents[0].ID
	in:=[]SecurityWorkflowRequest{{0,"acknowledge","",""},{1,"assign","team-1",""},{2,"start_investigation","",""}}
	for _,v:=range in {
		var code int
		s,_,code=applySecurityWorkflow(s,id,v,n)
		if code!=200 { t.Fatal(code) }
	}
	for i:=3;i<securityWorkflowLimit;i++ {
		a,d:="record_action","patch_attempt_reported"
		if i%2==0 { a,d="resume_investigation","" }
		var code int
		s,_,code=applySecurityWorkflow(s,id,SecurityWorkflowRequest{i,a,"",d},n)
		if code!=200 { t.Fatal(i,code) }
	}
	if _,_,code:=applySecurityWorkflow(s,id,SecurityWorkflowRequest{securityWorkflowLimit,"resume_investigation","",""},n);code!=409 { t.Fatal(code) }
	if len(s.SecurityIncidents[0].Workflow.History)!=securityWorkflowLimit { t.Fatal("history truncated") }
}

func TestSecurityWorkflowAuthenticatedPersistenceAndHTML(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	seed:=securityWorkflowFixture(t,n)
	id:=seed.SecurityIncidents[0].ID
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.SecurityIncidents=seed.SecurityIncidents
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	call:=func(method,path,body string,admin,browser bool,want int) string {
		t.Helper()
		req,e:=http.NewRequest(method,server.URL+path,bytes.NewBufferString(body))
		if e!=nil { t.Fatal(e) }
		req.Header.Set("Content-Type","application/json")
		if admin { req.SetBasicAuth("lab-admin",string(pw)) }
		if browser { req.Header.Set("Origin","https://example.invalid") }
		resp,e:=c.Do(req)
		if e!=nil { t.Fatal(e) }
		defer resp.Body.Close()
		b,e:=io.ReadAll(resp.Body)
		if e!=nil || resp.StatusCode!=want || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,want,string(b),e) }
		return string(b)
	}
	path:="/lab/security-incidents/"+id+"/workflow"
	b,e:=json.Marshal(SecurityWorkflowRequest{0,"acknowledge","",""})
	if e!=nil { t.Fatal(e) }
	call("POST",path,string(b),false,false,401)
	call("POST",path,string(b),true,true,403)
	call("POST",path,`{"action":"acknowledge","assignee":"","disposition":""}`,true,false,400)
	call("POST",path,string(b),true,false,200)
	call("POST",path,string(b),true,false,409)
	call("GET","/lab/security-incidents-report","",false,false,401)
	page:=call("GET","/lab/security-incidents-report","",true,false,200)
	if !strings.Contains(page,"Security review workbench") || !strings.Contains(page,"acknowledged") || !strings.Contains(page,id) { t.Fatal(page) }
	store,e:=loadStore(dir)
	if e!=nil || store.s.SecurityIncidents[0].WorkflowState().Revision!=1 { t.Fatal(e) }
}
