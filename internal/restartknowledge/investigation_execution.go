package restartknowledge

import "time"

type ExecutionRow struct {
 Assignment AssignmentEvent `json:"assignment"`
 AssignmentStatus string `json:"assignment_status"`
 Progress ExecutionProgress `json:"progress"`
 FindingAt *time.Time `json:"finding_reported_at,omitempty"`
 Comparison *FindingComparison `json:"finding_comparison,omitempty"`
}
type ExecutionReport struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 NotStarted int `json:"current_not_started"`
 Started int `json:"current_started"`
 Findings int `json:"current_finding_reported"`
 Complete int `json:"current_review_complete_reported"`
 Retained int `json:"noncurrent_progress_records"`
 Rows []ExecutionRow `json:"rows"`
 History []ExecutionEvent `json:"history"`
 ConflictReview *ConflictReviewReport `json:"conflict_review,omitempty"`
 Limitation string `json:"limitation"`
}

func ReviewExecution(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time) ExecutionReport {
 invalid:=ExecutionReport{Status:"invalid_context",Rows:[]ExecutionRow{},History:[]ExecutionEvent{},Limitation:"Administrator-reported investigation activity only, not verified technician execution, evidence sufficiency or repair. Progress is tied to the exact assignment revision. Reassignment, release or changed evidence does not transfer progress. Completion does not change evidence readiness, dependency gates or collection state."}
 a:=ReviewAssignments(w,f,t,now)
 if a.Status=="invalid_context"{return invalid}
 progress,ok:=replayExecution(w.ExecutionHistory,w.AssignmentHistory,w.OpenedAt,now);if !ok{return invalid}
 active:=map[int]string{};for _,v:=range a.Active{active[v.Revision]=v.Status}
 out:=invalid;out.Status="no_assignments";out.Revision=len(w.ExecutionHistory);out.History=append(out.History,w.ExecutionHistory...)
 findingTimes:=map[int]time.Time{}
 for _,event:=range w.ExecutionHistory{if event.Action=="report_finding"{findingTimes[event.AssignmentRevision]=event.At}}
 for _,v:=range w.AssignmentHistory{
  if v.Action!="assign"{continue}
  status,isActive:=active[v.Revision]
  p,started:=progress[v.Revision]
  if !isActive&&!started{continue}
  if !isActive{status="released_or_reassigned"}
  if !started{p=ExecutionProgress{AssignmentRevision:v.Revision,Stage:"not_started",UpdatedAt:v.At}}
  if status=="current"{
   switch p.Stage{case "not_started":out.NotStarted++;case "started":out.Started++;case "finding_reported":out.Findings++;case "review_complete_reported":out.Complete++;default:return invalid}
  }else if started{out.Retained++}
  row:=ExecutionRow{Assignment:v,AssignmentStatus:status,Progress:p}
  if at,ok:=findingTimes[v.Revision];ok{
   row.FindingAt=&at
   frow:=followupRowForDevice(f,v.Device)
   comparable:=isActive&&frow.Device==v.Device&&frow.RequestRevision==v.RequestRevision
   obs:=FindingObservation{Status:"unavailable"}
   if comparable&&frow.Status!="device_unavailable"{obs=findingObservation(w,v,t,now)}
   comparison:=CompareReportedFinding(p.Finding,at,comparable,obs,now)
   row.Comparison=&comparison
  }
  out.Rows=append(out.Rows,row)
 }
 findings:=[]ConflictFinding{}
 for _,row:=range out.Rows{
  if row.FindingAt!=nil&&row.Comparison!=nil{findings=append(findings,ConflictFinding{AssignmentRevision:row.Assignment.Revision,Finding:row.Progress.Finding,ReportedAt:*row.FindingAt,Comparison:*row.Comparison})}
 }
 review:=ReviewDiagnosticConflicts(findings,now)
 out.ConflictReview=&review
 if len(out.Rows)>0{out.Status="review_available"}
 return out
}

func ChangeExecution(w ClusterWorkspace,f FollowupReport,t CollectionTracking,in ExecutionRequest,now time.Time)(ClusterWorkspace,int){
 if !validExecutionRequest(in){return w,422}
 r:=ReviewExecution(w,f,t,now)
 if r.Status=="invalid_context"||r.Revision!=in.ExpectedRevision{return w,409}
 allowed:=false
 for _,v:=range r.Rows{if v.Assignment.Revision==in.AssignmentRevision&&v.AssignmentStatus=="current"{allowed=true}}
 if !allowed{return w,409}
 h,code:=appendExecution(w.ExecutionHistory,w.AssignmentHistory,in,w.OpenedAt,now);if code!=200{return w,code}
 next:=w;next.ExecutionHistory=h
 if !ValidWorkspace(next,now){return w,409}
 return next,200
}
