package main

import (
 "net/http"
 "time"

 "eop.local/s1lab/internal/diagnosticsession"
 "eop.local/s1lab/internal/selfhealth"
)
type CaseClosureRequest struct{
 ExpectedRevision uint64 `json:"expected_revision"`
 Confirm bool `json:"confirm"`
}
func(a *app)changeCaseResponsibility(w http.ResponseWriter,r *http.Request){
 if !a.actionAdmin(w,r){return}
 id,ok:=sessionID(r);if !ok{fail(w,400,"invalid session id");return}
 var in diagnosticsession.ResponsibilityRequest;if !decode(w,r,&in){return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 next,v,err:=diagnosticsession.ApplyResponsibility(a.s.s.DiagnosticSessions,id,in,time.Now().UTC())
 if err!=nil{fail(w,409,"responsibility transition rejected");return}
 state:=clone(a.s.s);state.DiagnosticSessions=next
 if err=a.s.saveRaw(state);err!=nil{fail(w,503,"case persistence unavailable");return}
 jsonOut(w,200,v)
}
// Uses one registry snapshot and validated retained source identities under the
// store lock. No assertion of physical repair or independent human identity.
func caseClosureEvidence(s *store,v diagnosticsession.Session,h selfhealth.Report,r selfhealth.RiskReport)(diagnosticsession.ClosureEvidence,bool){
 e:=diagnosticsession.ClosureEvidence{ReviewedAt:h.AsOf}
 if v.Case==nil||v.ClosedAt!=nil||!h.AsOf.Equal(r.AsOf)||platformScanState(s.incidentScanStatus,s.incidentScanAt,h.AsOf)!="completed"||selfhealth.ValidateIncidentLedger(s.s.PlatformIncidents,h.AsOf)!=nil{return e,false}
 link:=v.Case.Link
 i:=caseIncident(s.s.PlatformIncidents,link.IncidentID)
 if i==nil||i.Component!=link.Component||i.Rule!=link.IncidentRule||!i.OpenedAt.Equal(link.IncidentOpenedAt)||i.RecoveredAt==nil{return e,false}
 e.RecoveredAt=*i.RecoveredAt
 for _,active:=range s.s.PlatformIncidents.Active{if active.Component==link.Component{return e,false}}
 found:=false
 for _,row:=range h.Rows{if row.Component==link.Component&&row.Status=="observed"&&row.Active==0&&row.GoodStreak>=2&&row.LastFinished!=nil{e.LastFinished=*row.LastFinished;found=true}}
 if !found{return e,false}
 if link.TaskID!=0{
  if _,err:=selfhealth.PreventiveRows(s.s.PlatformPreventive,r);err!=nil{return e,false}
  t:=caseTask(s.s.PlatformPreventive,link.TaskID)
  if t==nil||t.Component!=link.Component||t.Rule!=link.TaskRule||!t.OpenedAt.Equal(*link.TaskOpenedAt)||t.Stage!="closed"||t.ClosedAt==nil||len(t.Attempts)==0||t.Attempts[len(t.Attempts)-1].Outcome!="observed_baseline_restored"{return e,false}
  stamp:=*t.ClosedAt;e.TaskRestoredAt=&stamp
 }
 e.CaptureAt=v.Captures[len(v.Captures)-1].At
 return e,diagnosticsession.ClosureReady(v,e)
}
func(a *app)closeReviewedCase(w http.ResponseWriter,r *http.Request){
 if !a.actionAdmin(w,r){return}
 id,ok:=sessionID(r);if !ok{fail(w,400,"invalid session id");return}
 var in CaseClosureRequest;if !decode(w,r,&in){return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 h,risk:=a.s.health.Snapshot()
 l:=a.s.s.DiagnosticSessions
 if !in.Confirm||!diagnosticsession.Validate(l,h.AsOf){fail(w,409,"closure review rejected");return}
 for _,v:=range l.Sessions{if v.ID==id{
  e,ok:=caseClosureEvidence(a.s,v,h,risk)
  if !ok||v.Revision!=in.ExpectedRevision{fail(w,409,"fresh recovery, responsibility and assessed capture required");return}
  next,closed,err:=diagnosticsession.CloseReviewedCase(l,id,in.ExpectedRevision,e)
  if err!=nil{fail(w,409,"closure review rejected");return}
  state:=clone(a.s.s);state.DiagnosticSessions=next
  if err=a.s.saveRaw(state);err!=nil{fail(w,503,"case persistence unavailable");return}
  jsonOut(w,200,closed);return
 }}
 fail(w,404,"case not found")
}
