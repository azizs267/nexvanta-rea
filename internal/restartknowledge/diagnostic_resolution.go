package restartknowledge

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "sort"
 "time"
)

type ResolutionRow struct {
 ResolutionTarget
 ReviewKind string `json:"review_kind"`
 Stage string `json:"stage"`
 Progress *ResolutionProgress `json:"progress,omitempty"`
 RevisedComparison *FindingComparison `json:"revised_finding_comparison,omitempty"`
}
type ResolutionReport struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 Current int `json:"current_progress_records"`
 Retained int `json:"noncurrent_progress_records"`
 Omitted int `json:"omitted_queue_targets"`
 Rows []ResolutionRow `json:"rows"`
 Noncurrent []ResolutionProgress `json:"noncurrent_progress"`
 History []ResolutionEvent `json:"history"`
 Limitation string `json:"limitation"`
}

func validResolutionHistory(w ClusterWorkspace,now time.Time)bool{
 if _,ok:=replayResolution(w.ResolutionHistory,w.OpenedAt,now);!ok{return false}
 for _,e:=range w.ResolutionHistory{
  if e.FindingRevision>len(w.ExecutionHistory){return false}
  f:=w.ExecutionHistory[e.FindingRevision-1]
  if f.Revision!=e.FindingRevision||f.Action!="report_finding"||f.AssignmentRevision!=e.AssignmentRevision||e.At.Before(f.At){return false}
  for _,later:=range w.ExecutionHistory[e.FindingRevision:]{
   if later.At.Before(e.At)&&later.AssignmentRevision==e.AssignmentRevision&&later.Action=="report_finding"{return false}
  }
 }
 return true
}

func ReviewResolutionTracking(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time)ResolutionReport{
 invalid:=ResolutionReport{Status:"invalid_context",Rows:[]ResolutionRow{},Noncurrent:[]ResolutionProgress{},History:[]ResolutionEvent{},Limitation:"Administrator-reported re-investigation only. Revised findings are separate from original findings. Review completion does not resolve the diagnostic conflict, remove queue entries, close evidence requirements or verify repair. Context changes require fresh review. Only displayed current conflict targets can be updated."}
 e:=ReviewExecution(w,f,t,now)
 if e.Status=="invalid_context"||e.ConflictReview==nil||e.ConflictReview.Status=="invalid_context"{return invalid}
 progress,ok:=replayResolution(w.ResolutionHistory,w.OpenedAt,now);if !ok{return invalid}
 findings:=map[int]ExecutionEvent{}
 for _,v:=range w.ExecutionHistory{if v.Action=="report_finding"{findings[v.AssignmentRevision]=v}}
 rows:=map[int]ExecutionRow{};for _,v:=range e.Rows{rows[v.Assignment.Revision]=v}
 out:=invalid;out.Status="no_current_targets";out.Revision=len(w.ResolutionHistory);out.Omitted=e.ConflictReview.Omitted;out.History=append(out.History,w.ResolutionHistory...)
 current:=map[int]bool{}
 for _,item:=range e.ConflictReview.Items{
  row,ok:=rows[item.AssignmentRevision];if !ok||row.Comparison==nil{return invalid}
  original,ok:=findings[item.AssignmentRevision];if !ok{return invalid}
  frow:=followupRowForDevice(f,row.Assignment.Device)
  if frow.Device!=row.Assignment.Device||frow.RequestRevision!=row.Assignment.RequestRevision{return invalid}
  obs:=findingObservation(w,row.Assignment,t,now)
  if frow.Status=="device_unavailable"{obs=FindingObservation{Status:"unavailable"}}
  // Include source/code, exact finding event, full current evidence context and
  // observed timestamps/counts; a stable comparison label alone is insufficient.
  b,err:=json.Marshal(struct{Source string;Code uint32;Original ExecutionEvent; Evidence string;Observation FindingObservation;Comparison FindingComparison;Kind string}{w.Source,w.Code,original,evidenceContext(w,frow),obs,*row.Comparison,item.Kind})
  if err!=nil{return invalid};sum:=sha256.Sum256(b)
  target:=ResolutionTarget{item.AssignmentRevision,original.Revision,hex.EncodeToString(sum[:])}
  v:=ResolutionRow{ResolutionTarget:target,ReviewKind:item.Kind,Stage:"not_started"}
  if p,ok:=progress[target.AssignmentRevision];ok&&p.ResolutionTarget==target{
   copy:=p;v.Progress=&copy;v.Stage=p.Stage;current[target.AssignmentRevision]=true;out.Current++
   if p.Finding!=""{c:=CompareReportedFinding(p.Finding,p.FindingAt,true,obs,now);v.RevisedComparison=&c}
  }
  out.Rows=append(out.Rows,v)
 }
 for id,p:=range progress{if !current[id]{out.Noncurrent=append(out.Noncurrent,p)}}
 sort.Slice(out.Noncurrent,func(i,j int)bool{return out.Noncurrent[i].AssignmentRevision<out.Noncurrent[j].AssignmentRevision})
 out.Retained=len(out.Noncurrent)
 if len(out.Rows)>0{out.Status="review_available"}
 return out
}

func ChangeResolutionTracking(w ClusterWorkspace,f FollowupReport,t CollectionTracking,in ResolutionRequest,now time.Time)(ClusterWorkspace,int){
 if !validResolutionRequest(in){return w,422}
 r:=ReviewResolutionTracking(w,f,t,now);if r.Status=="invalid_context"{return w,409}
 targets:=[]ResolutionTarget{};for _,v:=range r.Rows{targets=append(targets,v.ResolutionTarget)}
 history,code:=appendResolution(w.ResolutionHistory,targets,in,w.OpenedAt,now);if code!=200{return w,code}
 next:=w;next.ResolutionHistory=history
 if !ValidWorkspace(next,now){return w,409}
 return next,200
}
