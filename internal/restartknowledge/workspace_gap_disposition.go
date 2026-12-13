package restartknowledge

import (
 "sort"
 "time"
)

type GapDispositionRow struct {
 GapDispositionTarget
 Review HypothesisGapReview `json:"review"`
 Status string `json:"disposition_status"`
 Current *GapDispositionEvent `json:"current_decision,omitempty"`
 Age GapReviewAge `json:"review_age"`
}
type GapDispositionReport struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 Total int `json:"review_opportunities"`
 Current int `json:"current_decisions"`
 Pending int `json:"decisions_pending"`
 Omitted int `json:"omitted_opportunities"`
 DecisionCounts *GapDecisionCounts `json:"decision_counts,omitempty"`
 Rows []GapDispositionRow `json:"rows"`
 Noncurrent []GapDispositionEvent `json:"noncurrent_decisions"`
 History []GapDispositionEvent `json:"history"`
 Limitation string `json:"limitation"`
}

func validGapDispositionHistory(w ClusterWorkspace,now time.Time)bool{
 if _,ok:=replayGapDispositions(w.GapDispositionHistory,w.OpenedAt,now);!ok{return false}
 for _,e:=range w.GapDispositionHistory{
  if e.RequestRevision>w.Revision{return false}
  r:=w.Reviews[e.RequestRevision-2]
  if r.Device!=e.Device||r.Finding!="follow_up_requested"||e.At.Before(r.At){return false}
  for _,later:=range w.Reviews[e.RequestRevision-1:]{
   if later.Device==e.Device&&later.Finding=="follow_up_requested"&&later.At.Before(e.At){return false}
  }
 }
 return true
}

// Consume server-generated workspace report projections only. The current
// decision never removes a confirmation gap or changes collection lifecycle.
func ReviewGapDispositions(w ClusterWorkspace,f FollowupReport,report WorkspaceDiagnosticReport,now time.Time) GapDispositionReport {
 invalid:=GapDispositionReport{Status:"invalid_context",Rows:[]GapDispositionRow{},Noncurrent:[]GapDispositionEvent{},History:[]GapDispositionEvent{},Limitation:"Lab administrator reported review decisions, not verified inspection, collection, diagnosis or closure. Exact current endpoint evidence and request context must match. All opportunities remain reviewable, including reviewed gaps. Only displayed targets may be changed."}
 if !ValidWorkspace(w,now)||report.Source!=w.Source||report.Code!=w.Code||!report.AsOf.Equal(now)||(report.Status!="review_available"&&report.Status!="no_followup_requests")||len(report.Endpoints)!=len(f.Rows)||len(f.Rows)>WorkspaceReviewLimit{return invalid}
 outcomes:=SummarizeFleetOutcomes([]OutcomeInput{{Workspace:w,Followups:f}},now)
 if outcomes.Status!="review_available"&&outcomes.Status!="no_followup_requests"{return invalid}
 active,ok:=replayGapDispositions(w.GapDispositionHistory,w.OpenedAt,now);if !ok{return invalid}
 out:=invalid;out.Status="no_review_opportunities";out.Revision=len(w.GapDispositionHistory);out.History=append(out.History,w.GapDispositionHistory...)
 seen:=map[string]bool{};current:=map[gapDispositionKey]bool{}
 for _,endpoint:=range report.Endpoints{
  row:=followupRowForDevice(f,endpoint.Device)
  if seen[endpoint.Device]||row.Device!=endpoint.Device||row.RequestRevision!=endpoint.RequestRevision||!row.RequestedAt.Equal(endpoint.RequestedAt)||endpoint.SelectedHypothesis==nil{return invalid}
  seen[endpoint.Device]=true
  confirmation:=ReviewEndpointHypothesisConfirmation(endpoint,w.Source,w.Code,now)
  input:=GapWorkspaceInput{Source:w.Source,Code:w.Code,Endpoints:[]GapEndpointInput{{Device:row.Device,RequestRevision:row.RequestRevision,Confirmation:confirmation}}}
  gaps:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{input})
  if gaps.Status!="review_available"||gaps.Queue==nil||gaps.Queue.Omitted!=0{return invalid}
  for _,review:=range gaps.Queue.Items{
   kind:=review.CollectionKind
   if kind==""{kind="context";if len(review.CheckKinds)==1{kind=review.CheckKinds[0]}}
   hash:=gapDispositionFingerprint(review,struct{FollowupContext string; Selected *SelectedHypothesisEvidence; Evidence []DiagnosticReportEvidence; Confirmation HypothesisConfirmationReport}{evidenceContext(w,row),endpoint.SelectedHypothesis,endpoint.Evidence,confirmation})
   target:=GapDispositionTarget{Device:row.Device,RequestRevision:row.RequestRevision,Kind:kind,Context:hash}
   if !validGapDisposition(GapDispositionRequest{0,target,"reviewed_gap"}){return invalid}
   v:=GapDispositionRow{GapDispositionTarget:target,Review:review,Status:"decision_pending"}
   if old,ok:=active[target.key()];ok&&old.Context==target.Context{copy:=old;v.Current=&copy;v.Status="current_decision";out.Current++;current[target.key()]=true}else{out.Pending++}
   var previous *GapDispositionEvent
   if old,ok:=active[target.key()];ok&&v.Current==nil{copy:=old;previous=&copy}
   v.Age=AssessGapReviewAge(row.RequestedAt,now,v.Current,previous)
   if v.Age.Status=="invalid_context"{return invalid}
   out.Rows=append(out.Rows,v)
  }
 }
 for key,e:=range active{if !current[key]{out.Noncurrent=append(out.Noncurrent,e)}}
 sort.Slice(out.Noncurrent,func(i,j int)bool{return out.Noncurrent[i].Revision<out.Noncurrent[j].Revision})
 sort.Slice(out.Rows,func(i,j int)bool{a,b:=out.Rows[i],out.Rows[j];if a.Review.rank!=b.Review.rank{return a.Review.rank<b.Review.rank};if a.Review.Checks!=b.Review.Checks{return a.Review.Checks>b.Review.Checks};if a.Device!=b.Device{return a.Device<b.Device};return a.Kind<b.Kind})
 out.Total=len(out.Rows)
 counts:=GapDecisionCounts{Total:out.Total,Pending:out.Pending,Noncurrent:len(out.Noncurrent),History:len(out.History)}
 for _,v:=range out.Rows{if v.Current!=nil&&!counts.record(v.Current.Decision){return invalid};if !counts.Aging.record(v.Age){return invalid}}
 if out.Total>0{out.Status="review_available"}
 if out.Total>HypothesisGapQueueLimit{out.Omitted=out.Total-HypothesisGapQueueLimit;out.Rows=out.Rows[:HypothesisGapQueueLimit]}
 counts.Omitted=out.Omitted
 if !validGapDecisionCounts(counts)||counts.current()!=out.Current||counts.current()+counts.Noncurrent!=len(active){return invalid}
 out.DecisionCounts=&counts
 return out
}

func ChangeGapDisposition(w ClusterWorkspace,f FollowupReport,report WorkspaceDiagnosticReport,in GapDispositionRequest,now time.Time)(ClusterWorkspace,int){
 if !validGapDisposition(in){return w,422}
 r:=ReviewGapDispositions(w,f,report,now)
 if r.Status=="invalid_context"{return w,409}
 targets:=[]GapDispositionTarget{};for _,v:=range r.Rows{targets=append(targets,v.GapDispositionTarget)}
 history,code:=appendGapDisposition(w.GapDispositionHistory,targets,in,w.OpenedAt,now);if code!=200{return w,code}
 next:=w;next.GapDispositionHistory=history
 if !ValidWorkspace(next,now){return w,409}
 return next,200
}
