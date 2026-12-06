package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const aiGatewayFactLimit=32
const aiGatewayCheckLimit=8
const aiGatewayRequestLimit=16384
const aiGatewayResponseLimit=4096
const aiGatewayCallLimit=30
const aiGatewayTimeout=2*time.Second

// Provider is a planner, not an authority: it may select existing indices only.
type AIPlanRequest struct {
	Version string `json:"version"`
	Model string `json:"model"`
	Intent string `json:"intent"`
	Facts []AssistantFact `json:"facts"`
	Checks []string `json:"checks"`
}
type AIPlan struct {
	Facts []int `json:"fact_indices"`
	Checks []int `json:"check_indices"`
}
type AIGatewayStats struct {
	Enabled bool `json:"enabled"`
	Attempted int `json:"attempted"`
	Accepted int `json:"accepted"`
	Fallback int `json:"fallback"`
	Skipped int `json:"skipped"`
	Busy bool `json:"busy"`
	CallLimit int `json:"process_call_limit"`
}
type AIGateway struct {
	governance sync.Mutex
	target,model string
	client *http.Client
	mu sync.Mutex
	stats AIGatewayStats
}

func newAIGateway(raw,model string)(*AIGateway,error) {
	u,e:=url.Parse(raw)
	if e!=nil || u.Scheme!="http" || u.Hostname()!="127.0.0.1" || u.User!=nil || u.RawQuery!="" || u.ForceQuery || u.Fragment!="" || u.RawPath!="" || u.Path!="/diagnostic-plan" || !securityAssignmentID.MatchString(model) {
		return nil,errors.New("invalid loopback diagnostic planner configuration")
	}
	p,e:=strconv.Atoi(u.Port())
	if e!=nil || p<1024 || p>65535 {return nil,errors.New("invalid planner port")}
	c:=&http.Client{Timeout:aiGatewayTimeout,Transport:&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,DisableKeepAlives:true,MaxResponseHeaderBytes:8192},CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}
	return &AIGateway{target:u.String(),model:model,client:c,stats:AIGatewayStats{Enabled:true,CallLimit:aiGatewayCallLimit}},nil
}
func (g *AIGateway) snapshot() AIGatewayStats {
	if g==nil {return AIGatewayStats{CallLimit:aiGatewayCallLimit}}
	g.mu.Lock();defer g.mu.Unlock()
	return g.stats
}
func (g *AIGateway) skip() {
	g.mu.Lock();defer g.mu.Unlock()
	g.stats.Skipped++
}
func (g *AIGateway) reserve() bool {
	g.mu.Lock();defer g.mu.Unlock()
	if g.stats.Busy || g.stats.Attempted>=aiGatewayCallLimit {g.stats.Skipped++;return false}
	g.stats.Busy=true;g.stats.Attempted++
	return true
}
func (g *AIGateway) finish(accepted bool) {
	g.mu.Lock();defer g.mu.Unlock()
	g.stats.Busy=false
	if accepted {g.stats.Accepted++} else {g.stats.Fallback++}
}

func parseAIPlan(b []byte,nf,nc int)(AIPlan,bool) {
	d:=json.NewDecoder(bytes.NewReader(b))
	start,e:=d.Token()
	if e!=nil || start!=json.Delim('{') {return AIPlan{},false}
	seen:=map[string]bool{}
	p:=AIPlan{}
	for d.More() {
		k,e:=d.Token()
		name,ok:=k.(string)
		if e!=nil || !ok || seen[name] {return AIPlan{},false}
		seen[name]=true
		var raw json.RawMessage
		if d.Decode(&raw)!=nil || bytes.Equal(bytes.TrimSpace(raw),[]byte("null")) {return AIPlan{},false}
		var items []int
		// Decode each array entry explicitly: null into int would become zero.
		var entries []json.RawMessage
		if json.Unmarshal(raw,&entries)!=nil || entries==nil {return AIPlan{},false}
		items=[]int{}
		for _,entry:=range entries {var v int;if bytes.Equal(bytes.TrimSpace(entry),[]byte("null")) || json.Unmarshal(entry,&v)!=nil {return AIPlan{},false};items=append(items,v)}
		switch name {case "fact_indices":p.Facts=items;case "check_indices":p.Checks=items;default:return AIPlan{},false}
	}
	if _,e=d.Token();e!=nil || len(seen)!=2 || d.Decode(new(any))!=io.EOF {return AIPlan{},false}
	valid:=func(v []int,n int)bool{
		if len(v)>n || (n>0 && len(v)==0) {return false}
		m:=map[int]bool{}
		for _,i:=range v {if i<0 || i>=n || m[i] {return false};m[i]=true}
		return true
	}
	return p,valid(p.Facts,nf)&&valid(p.Checks,nc)
}

func aiPlanEligible(r DiagnosticAssistantAnswer) bool {
	if r.Status!="answered" || len(r.Facts)==0 || len(r.Facts)>aiGatewayFactLimit || len(r.NextChecks)>aiGatewayCheckLimit {return false}
	switch r.Intent {case "restart","endpoint_summary","history","fleet":default:return false}
	for _,f:=range r.Facts {if f.SourceClass!="" && f.SourceClass!="native" && f.SourceClass!="synthetic" {return false}}
	return true
}

// Local authoritative answer is never overwritten. Only evidence/check
// highlights can be proposed. No user question, device ID or raw event is sent.
func (g *AIGateway) plan(ctx context.Context,r DiagnosticAssistantAnswer) (*AIPlan,string) {
	if g==nil {return nil,"disabled"}
	if !aiPlanEligible(r) {g.skip();return nil,"not_eligible"}
	body,e:=json.Marshal(AIPlanRequest{Version:"diagnostic-plan-v1",Model:g.model,Intent:r.Intent,Facts:r.Facts,Checks:r.NextChecks})
	if e!=nil || len(body)>aiGatewayRequestLimit {g.skip();return nil,"not_eligible"}
	if !g.reserve() {return nil,"budget_or_busy"}
	accepted:=false
	defer func(){g.finish(accepted)}()
	ctx,cancel:=context.WithTimeout(ctx,aiGatewayTimeout);defer cancel()
	req,e:=http.NewRequestWithContext(ctx,http.MethodPost,g.target,bytes.NewReader(body))
	if e!=nil {return nil,"provider_unavailable"}
	req.Header.Set("Content-Type","application/json")
	resp,e:=g.client.Do(req)
	if e!=nil {return nil,"provider_unavailable"}
	defer resp.Body.Close()
	if resp.StatusCode!=200 || resp.Header.Get("Content-Type")!="application/json" {return nil,"invalid_provider_response"}
	b,e:=io.ReadAll(io.LimitReader(resp.Body,aiGatewayResponseLimit+1))
	if e!=nil || len(b)>aiGatewayResponseLimit {return nil,"invalid_provider_response"}
	p,ok:=parseAIPlan(b,len(r.Facts),len(r.NextChecks))
	if !ok {return nil,"invalid_provider_response"}
	accepted=true
	return &p,"accepted"
}
func (a *app) getAIGatewayStatus(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) {return}
	jsonOut(w,200,a.aiGateway.snapshot())
}
