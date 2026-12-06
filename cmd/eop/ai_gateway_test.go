package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func gatewayAnswer() DiagnosticAssistantAnswer {
	return DiagnosticAssistantAnswer{Intent:"restart",Status:"answered",Answer:"Root cause remains unknown.",Facts:[]AssistantFact{{"unified-diagnostics:finding:0","synthetic","Bugcheck markers observed."},{"unified-diagnostics:coverage","","system: synthetic"}},NextChecks:[]string{"Review dump metadata."}}
}

func TestAIGatewayConfigurationAndPlan(t *testing.T) {
	for _,target:=range []string{"https://127.0.0.1:8080/diagnostic-plan","http://localhost:8080/diagnostic-plan","http://example.com:8080/diagnostic-plan","http://127.0.0.1:80/diagnostic-plan","http://127.0.0.1:8080/diagnostic-plan?x=1","http://user@127.0.0.1:8080/diagnostic-plan","http://127.0.0.1:8080/other"} {
		if _,e:=newAIGateway(target,"lab-model");e==nil {t.Fatal(target)}
	}
	for _,raw:=range []string{
		`{"fact_indices":[0],"check_indices":[0],"answer":"verified fix"}`,
		`{"fact_indices":[0],"fact_indices":[1],"check_indices":[0]}`,
		`{"fact_indices":[2],"check_indices":[0]}`,
		`{"fact_indices":[0,0],"check_indices":[0]}`,
		`{"fact_indices":[null],"check_indices":[0]}`,
		`{"fact_indices":[],"check_indices":[0]}`,
		`{"fact_indices":[0],"check_indices":null}`,
		`{"fact_indices":[0],"check_indices":[0]} {}`,
	} {if _,ok:=parseAIPlan([]byte(raw),2,1);ok {t.Fatal(raw)}}
	if p,ok:=parseAIPlan([]byte(`{"fact_indices":[1,0],"check_indices":[0]}`),2,1);!ok || len(p.Facts)!=2 || p.Facts[0]!=1 {t.Fatal(p)}
}
func TestAIGatewayMinimizedPayloadAndFallback(t *testing.T) {
	ch:=make(chan string,2)
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		b,_:=io.ReadAll(r.Body);ch<-string(b)
		w.Header().Set("Content-Type","application/json")
		if len(ch)==1 {_,_=io.WriteString(w,`{"fact_indices":[1],"check_indices":[0]}`)} else {_,_=io.WriteString(w,`{"fact_indices":[99],"check_indices":[0]}`)}
	}))
	defer srv.Close()
	g,e:=newAIGateway(srv.URL+"/diagnostic-plan","lab-model")
	if e!=nil {t.Fatal(e)}
	r:=gatewayAnswer()
	r.Answer="PRIVATE-ANSWER"
	p,status:=g.plan(context.Background(),r)
	if p==nil || status!="accepted" || p.Facts[0]!=1 {t.Fatal(status,p)}
	p,status=g.plan(context.Background(),r)
	if p!=nil || status!="invalid_provider_response" || len(r.Facts)!=2 {t.Fatal(status,p)}
	for i:=0;i<2;i++ {
		body:=<-ch
		for _,forbidden:=range []string{"PRIVATE-ANSWER","question","device_id","as_of","system_record_ids"} {if strings.Contains(body,forbidden) {t.Fatal(body)}}
		var request AIPlanRequest
		if json.Unmarshal([]byte(body),&request)!=nil || request.Model!="lab-model" || len(request.Facts)!=2 {t.Fatal(body)}
	}
	st:=g.snapshot()
	if st.Attempted!=2 || st.Accepted!=1 || st.Fallback!=1 || st.Busy {t.Fatal(st)}
}
func TestAIGatewayBudgetAndTimeout(t *testing.T) {
	srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=io.Copy(io.Discard,r.Body);select {case <-r.Context().Done():case <-time.After(200*time.Millisecond):}}))
	defer srv.Close()
	g,e:=newAIGateway(srv.URL+"/diagnostic-plan","lab-model")
	if e!=nil {t.Fatal(e)}
	r:=gatewayAnswer()
	ctx,cancel:=context.WithTimeout(context.Background(),20*time.Millisecond);defer cancel()
	if p,status:=g.plan(ctx,r);p!=nil || status!="provider_unavailable" {t.Fatal(status,p)}
	g.mu.Lock();g.stats.Attempted=aiGatewayCallLimit;g.mu.Unlock()
	if p,status:=g.plan(context.Background(),r);p!=nil || status!="budget_or_busy" {t.Fatal(status,p)}
	r.Status="unsupported_question"
	if p,status:=g.plan(context.Background(),r);p!=nil || status!="not_eligible" {t.Fatal(status,p)}
	var disabled *AIGateway
	if p,status:=disabled.plan(context.Background(),r);p!=nil || status!="disabled" {t.Fatal(status,p)}
	if st:=g.snapshot();st.Fallback!=1 || st.Skipped!=2 {t.Fatal(st)}
}
func TestAIGatewayDefaultStatusAPI(t *testing.T) {
	dir,_,srv,c,_:=lab(t)
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	req,e:=http.NewRequest("GET",srv.URL+"/lab/ai-gateway-status",nil)
	if e!=nil {t.Fatal(e)}
	resp,e:=c.Do(req)
	if e!=nil {t.Fatal(e)}
	resp.Body.Close()
	if resp.StatusCode!=401 {t.Fatal(resp.StatusCode)}
	req,e=http.NewRequest("GET",srv.URL+"/lab/ai-gateway-status",nil)
	if e!=nil {t.Fatal(e)}
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e=c.Do(req)
	if e!=nil {t.Fatal(e)}
	defer resp.Body.Close()
	var st AIGatewayStats
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&st)!=nil || st.Enabled || st.CallLimit!=aiGatewayCallLimit || resp.Header.Get("Cache-Control")!="no-store" {t.Fatal(st)}
}
