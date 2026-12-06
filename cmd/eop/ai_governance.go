package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"net/http"
	"time"
)

const aiAuditLimit=128
const aiDailyLimit=10
const aiCircuitFailures=3
const aiCircuitCooldown=5*time.Minute
const aiApprovalLifetime=24*time.Hour

type AIPolicyRequest struct {
	ExpectedRevision int `json:"expected_revision"`
	Approve bool `json:"approve_minimized_sharing"`
}
type AIPolicy struct {
	Revision int `json:"revision"`
	Approved bool `json:"approved"`
	Configuration string `json:"configuration_fingerprint,omitempty"`
	ChangedAt time.Time `json:"changed_at"`
	Actor string `json:"actor"`
}
type AIAuditRecord struct {
	ID string `json:"id"`
	PolicyRevision int `json:"policy_revision"`
	Intent string `json:"intent"`
	StartedAt time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Status string `json:"status"`
	Facts int `json:"fact_count"`
	Checks int `json:"check_count"`
}
type AIGovernanceReport struct {
	AsOf time.Time `json:"as_of"`
	Policy AIPolicy `json:"policy"`
	SharingStatus string `json:"sharing_status"`
	CircuitStatus string `json:"circuit_status"`
	DailyReservations int `json:"utc_day_reservations"`
	DailyLimit int `json:"utc_day_limit"`
	AuditLimit int `json:"audit_limit"`
	Audit []AIAuditRecord `json:"audit"`
	Gateway AIGatewayStats `json:"gateway"`
	Limitation string `json:"limitation"`
}
func aiConfigFingerprint(g *AIGateway) string {
	if g==nil {return ""}
	h:=sha256.Sum256([]byte(g.target+"\x00"+g.model))
	return hex.EncodeToString(h[:])
}
func aiSharingStatus(p AIPolicy,g *AIGateway,now time.Time) string {
	if g==nil {return "disabled"}
	if !p.Approved || p.Revision<=0 || p.Actor!="lab-admin" {return "approval_required"}
	if p.Configuration!=aiConfigFingerprint(g) {return "configuration_changed"}
	if p.ChangedAt.IsZero() || p.ChangedAt.After(now) || !now.Before(p.ChangedAt.Add(aiApprovalLifetime)) {return "approval_expired_or_invalid"}
	return "approved"
}
func aiAuditStatus(records []AIAuditRecord,now time.Time)(int,string) {
	count:=0
	failures:=0
	var latestFailure time.Time
	var prev time.Time
	if len(records)>aiAuditLimit {return 0,"invalid_audit"}
	ids:=map[string]bool{}
	for _,v:=range records {
		if !uuidRE.MatchString(v.ID) || ids[v.ID] || v.PolicyRevision<=0 || v.StartedAt.IsZero() || v.StartedAt.After(now) || v.StartedAt.Before(prev) || v.Facts<1 || v.Facts>aiGatewayFactLimit || v.Checks<0 || v.Checks>aiGatewayCheckLimit {return 0,"invalid_audit"}
		switch v.Intent {case "restart","endpoint_summary","history","fleet":default:return 0,"invalid_audit"}
		ids[v.ID]=true;prev=v.StartedAt
		if v.StartedAt.UTC().Format("2006-01-02")==now.UTC().Format("2006-01-02") {count++}
		if v.Status=="reserved" {
			if v.FinishedAt!=nil {return 0,"invalid_audit"}
			failures++;latestFailure=v.StartedAt
		} else {
			if v.FinishedAt==nil || v.FinishedAt.Before(v.StartedAt) || v.FinishedAt.After(now) {return 0,"invalid_audit"}
			prev=*v.FinishedAt
			switch v.Status {
			case "accepted":failures=0
			case "provider_unavailable","invalid_provider_response":failures++;latestFailure=*v.FinishedAt
			case "budget_or_busy","not_eligible": // conservative reservation; no provider health inference
			default:return 0,"invalid_audit"
			}
		}
	}
	if failures>=aiCircuitFailures {
		if now.Before(latestFailure.Add(aiCircuitCooldown)) {return count,"open"}
		return count,"probe_allowed"
	}
	return count,"closed"
}

// Serialize admission, policy changes and completion. Store lock is never held
// during network I/O. A durable reservation precedes every potential dispatch.
func (a *app) governedAIPlan(ctx context.Context,r DiagnosticAssistantAnswer)(*AIPlan,string) {
	g:=a.aiGateway
	if g==nil {return nil,"disabled"}
	if !g.governance.TryLock() {return nil,"governance_busy"}
	defer g.governance.Unlock()
	if !aiPlanEligible(r) {return nil,"not_eligible"}
	a.s.mu.Lock()
	now:=time.Now().UTC()
	s:=a.s.s
	if status:=aiSharingStatus(s.AIPolicy,g,now);status!="approved" {a.s.mu.Unlock();return nil,status}
	count,circuit:=aiAuditStatus(s.AIAudit,now)
	if circuit=="invalid_audit" || circuit=="open" {a.s.mu.Unlock();return nil,"circuit_"+circuit}
	if count>=aiDailyLimit || len(s.AIAudit)>=aiAuditLimit {a.s.mu.Unlock();return nil,"persistent_budget_exhausted"}
	if g.snapshot().Attempted>=aiGatewayCallLimit {a.s.mu.Unlock();return nil,"budget_or_busy"}
	record:=AIAuditRecord{ID:uuid(),PolicyRevision:s.AIPolicy.Revision,Intent:r.Intent,StartedAt:now,Status:"reserved",Facts:len(r.Facts),Checks:len(r.NextChecks)}
	s.AIAudit=append(append([]AIAuditRecord{},s.AIAudit...),record)
	if a.s.save(s)!=nil {a.s.mu.Unlock();return nil,"audit_persistence_unavailable"}
	a.s.mu.Unlock()
	p,status:=g.plan(ctx,r)
	a.s.mu.Lock();defer a.s.mu.Unlock()
	s=a.s.s
	i:=len(s.AIAudit)-1
	if i<0 || s.AIAudit[i].ID!=record.ID || s.AIAudit[i].Status!="reserved" {return nil,"audit_completion_unavailable"}
	stamp:=time.Now().UTC()
	if stamp.Before(record.StartedAt) {return nil,"audit_completion_unavailable"}
	record.FinishedAt=&stamp;record.Status=status
	s.AIAudit=append([]AIAuditRecord{},s.AIAudit...)
	s.AIAudit[i]=record
	if a.s.save(s)!=nil {return nil,"audit_completion_unavailable"}
	return p,status
}
func (a *app) changeAIPolicy(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) {return}
	if r.Header.Get("Origin")!="" || r.Header.Get("Sec-Fetch-Site")!="" {fail(w,403,"browser mutation not supported");return}
	var in AIPolicyRequest
	if !decode(w,r,&in) {return}
	g:=a.aiGateway
	if g!=nil {
		if !g.governance.TryLock() {fail(w,409,"provider admission in progress");return}
		defer g.governance.Unlock()
	}
	a.s.mu.Lock();defer a.s.mu.Unlock()
	s:=a.s.s
	now:=time.Now().UTC()
	if in.ExpectedRevision<0 || in.ExpectedRevision!=s.AIPolicy.Revision || s.AIPolicy.ChangedAt.After(now) {fail(w,409,"policy revision conflict");return}
	if in.Approve && g==nil {fail(w,409,"planner not configured");return}
	p:=AIPolicy{Revision:s.AIPolicy.Revision+1,Approved:in.Approve,ChangedAt:now,Actor:"lab-admin"}
	if in.Approve {p.Configuration=aiConfigFingerprint(g)}
	s.AIPolicy=p
	if a.s.save(s)!=nil {fail(w,503,"policy persistence unavailable");return}
	jsonOut(w,200,p)
}
func (a *app) readAIGovernance(w http.ResponseWriter,r *http.Request)(AIGovernanceReport,bool) {
	if !a.admin(w,r) {return AIGovernanceReport{},false}
	a.s.mu.Lock()
	now:=time.Now().UTC()
	p:=a.s.s.AIPolicy
	records:=append([]AIAuditRecord{},a.s.s.AIAudit...)
	a.s.mu.Unlock()
	count,circuit:=aiAuditStatus(records,now)
	return AIGovernanceReport{AsOf:now,Policy:p,SharingStatus:aiSharingStatus(p,a.aiGateway,now),CircuitStatus:circuit,DailyReservations:count,DailyLimit:aiDailyLimit,AuditLimit:aiAuditLimit,Audit:records,Gateway:a.aiGateway.snapshot(),Limitation:"Lab approval for minimized sharing to the configured loopback receiver, expires after 24 hours; not individual consent or anonymization. Audit records are reservations and observed outcomes, not proof of delivery or tamper-proof logs. Interrupted reservations remain indeterminate and count toward budgets and circuit failures. No eviction or reset; full audit fails closed. Circuit uses observed provider failures, not a health probe. No token or currency accounting, direct cloud integration or actual model verification."},true
}
func (a *app) getAIGovernance(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readAIGovernance(w,r);ok {jsonOut(w,200,out)}
}
var aiGovernanceTemplate=template.Must(template.New("ai-governance").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>AI governance</title><style>body{font:16px system-ui;max-width:1050px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:.5rem;border-bottom:1px solid #ddd}</style><a href="/lab/diagnostic-assistant">Assistant</a> · <a href="/lab/ai-governance">JSON</a><h1>AI governance review</h1><p>{{.AsOf}} · Sharing {{.SharingStatus}} · Circuit {{.CircuitStatus}}</p><p>Policy revision {{.Policy.Revision}} · UTC day reservations {{.DailyReservations}} / {{.DailyLimit}} · Retained audit {{len .Audit}} / {{.AuditLimit}}</p><p>Process attempts {{.Gateway.Attempted}} · Accepted {{.Gateway.Accepted}} · Fallback {{.Gateway.Fallback}}</p><p>{{.Limitation}}</p><h2>Request audit</h2><table><tr><th>Started</th><th>Intent</th><th>Policy revision</th><th>Outcome</th><th>Facts / checks</th></tr>{{range .Audit}}<tr><td>{{.StartedAt}}</td><td>{{.Intent}}</td><td>{{.PolicyRevision}}</td><td>{{.Status}}</td><td>{{.Facts}} / {{.Checks}}</td></tr>{{else}}<tr><td colspan="5">No retained reservations.</td></tr>{{end}}</table></html>`))
func (a *app) aiGovernancePage(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readAIGovernance(w,r);ok {w.Header().Set("Content-Type","text/html; charset=utf-8");_ = aiGovernanceTemplate.Execute(w,out)}
}
