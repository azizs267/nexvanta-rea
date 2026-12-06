package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAIGovernancePolicyAndCircuit(t *testing.T) {
	g,e:=newAIGateway("http://127.0.0.1:8765/diagnostic-plan","lab-model")
	if e!=nil {t.Fatal(e)}
	n:=time.Now().UTC()
	p:=AIPolicy{Revision:1,Approved:true,Configuration:aiConfigFingerprint(g),ChangedAt:n,Actor:"lab-admin"}
	if aiSharingStatus(p,g,n)!="approved" || aiSharingStatus(p,g,n.Add(24*time.Hour))!="approval_expired_or_invalid" || aiSharingStatus(AIPolicy{},g,n)!="approval_required" {t.Fatal(p)}
	other,e:=newAIGateway("http://127.0.0.1:8765/diagnostic-plan","other")
	if e!=nil || aiSharingStatus(p,other,n)!="configuration_changed" {t.Fatal(e)}
	records:=[]AIAuditRecord{}
	for i:=0;i<3;i++ {
		at:=n.Add(-time.Duration(3-i)*time.Second)
		records=append(records,AIAuditRecord{ID:uuid(),PolicyRevision:1,Intent:"restart",StartedAt:at,FinishedAt:&at,Status:"provider_unavailable",Facts:1,Checks:1})
	}
	_,status:=aiAuditStatus(records,n)
	if status!="open" {t.Fatal(status)}
	_,status=aiAuditStatus(records,n.Add(aiCircuitCooldown))
	if status!="probe_allowed" {t.Fatal(status)}
	records=append(records,AIAuditRecord{ID:uuid(),PolicyRevision:1,Intent:"restart",StartedAt:n,FinishedAt:&n,Status:"accepted",Facts:1,Checks:1})
	_,status=aiAuditStatus(records,n)
	if status!="closed" {t.Fatal(status)}
	records[0].ID=records[1].ID
	if _,status=aiAuditStatus(records,n);status!="invalid_audit" {t.Fatal(status)}
}

func TestAIGovernanceDurableReservationAndBudget(t *testing.T) {
	dir,_,_,_,_:=lab(t)
	a,_,e:=newApp(dir)
	if e!=nil {t.Fatal(e)}
	var calls atomic.Int32
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		calls.Add(1)
		st,e:=loadStore(dir)
		if e!=nil || len(st.s.AIAudit)==0 || st.s.AIAudit[len(st.s.AIAudit)-1].Status!="reserved" {t.Error("reservation missing before dispatch")}
		w.Header().Set("Content-Type","application/json")
		_,_=io.WriteString(w,`{"fact_indices":[0],"check_indices":[0]}`)
	}))
	defer srv.Close()
	a.aiGateway,e=newAIGateway(srv.URL+"/diagnostic-plan","lab-model")
	if e!=nil {t.Fatal(e)}
	r:=gatewayAnswer()
	if _,status:=a.governedAIPlan(context.Background(),r);status!="approval_required" {t.Fatal(status)}
	s:=a.s.s
	s.AIPolicy=AIPolicy{Revision:1,Approved:true,Configuration:aiConfigFingerprint(a.aiGateway),ChangedAt:time.Now().UTC(),Actor:"lab-admin"}
	if e=a.s.save(s);e!=nil {t.Fatal(e)}
	for i:=0;i<aiDailyLimit;i++ {
		if p,status:=a.governedAIPlan(context.Background(),r);status!="accepted" || p==nil {t.Fatal(status)}
	}
	// A new app/gateway has zero volatile usage but the same durable budget.
	b,_,e:=newApp(dir)
	if e!=nil {t.Fatal(e)}
	b.aiGateway,e=newAIGateway(srv.URL+"/diagnostic-plan","lab-model")
	if e!=nil {t.Fatal(e)}
	if _,status:=b.governedAIPlan(context.Background(),r);status!="persistent_budget_exhausted" {t.Fatal(status)}
	if len(b.s.s.AIAudit)!=aiDailyLimit || b.s.s.AIAudit[0].Status!="accepted" || calls.Load()!=aiDailyLimit {t.Fatal(b.s.s.AIAudit)}
}

func TestAIGovernanceInterruptedAndInvalidAudit(t *testing.T) {
	n:=time.Now().UTC()
	rows:=[]AIAuditRecord{}
	for i:=0;i<3;i++ {
		rows=append(rows,AIAuditRecord{ID:uuid(),PolicyRevision:1,Intent:"fleet",StartedAt:n,Status:"reserved",Facts:1,Checks:1})
	}
	if _,status:=aiAuditStatus(rows,n);status!="open" {t.Fatal(status)}
	rows[2].FinishedAt=&n
	if _,status:=aiAuditStatus(rows,n);status!="invalid_audit" {t.Fatal(status)}
}

func TestAIGovernanceAuthorizedPolicyAndReport(t *testing.T) {
	dir,_,srv,c,_:=lab(t)
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	for _,tc:=range []struct{auth,origin bool;body string;code int}{
		{false,false,`{"expected_revision":0,"approve_minimized_sharing":false}`,401},
		{true,true,`{"expected_revision":0,"approve_minimized_sharing":false}`,403},
		{true,false,`{"expected_revision":0,"approve_minimized_sharing":true}`,409},
		{true,false,`{"expected_revision":0,"approve_minimized_sharing":false}`,200},
		{true,false,`{"expected_revision":0,"approve_minimized_sharing":false}`,409},
	} {
		req,e:=http.NewRequest("POST",srv.URL+"/lab/ai-policy",strings.NewReader(tc.body))
		if e!=nil {t.Fatal(e)}
		req.Header.Set("Content-Type","application/json")
		if tc.auth {req.SetBasicAuth("lab-admin",string(pw))}
		if tc.origin {req.Header.Set("Origin","https://example.invalid")}
		resp,e:=c.Do(req)
		if e!=nil {t.Fatal(e)}
		resp.Body.Close()
		if resp.StatusCode!=tc.code {t.Fatal(resp.StatusCode,tc)}
	}
	req,e:=http.NewRequest("GET",srv.URL+"/lab/ai-governance",nil)
	if e!=nil {t.Fatal(e)}
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e:=c.Do(req)
	if e!=nil {t.Fatal(e)}
	defer resp.Body.Close()
	var out AIGovernanceReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&out)!=nil || out.Policy.Revision!=1 || out.SharingStatus!="disabled" || resp.Header.Get("Cache-Control")!="no-store" {t.Fatal(out)}
}
