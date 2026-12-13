package restartknowledge

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "sort"
 "time"
)

type AssignmentRow struct {
 WorkspaceAction
 Context string `json:"action_context"`
 AssignmentStatus string `json:"assignment_status"`
 SuggestedOwner string `json:"suggested_reported_owner,omitempty"`
 Current *AssignmentEvent `json:"current_assignment,omitempty"`
}
type RetainedAssignment struct {
 AssignmentEvent
 Status string `json:"status"`
}
type AssignmentReport struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 Current int `json:"current_assignments"`
 ReviewRequired int `json:"assignments_requiring_review"`
 Omitted int `json:"omitted_actions"`
 Rows []AssignmentRow `json:"rows"`
 Active []RetainedAssignment `json:"retained_assignments"`
 History []AssignmentEvent `json:"history"`
 Limitation string `json:"limitation"`
}

func validAssignmentHistory(w ClusterWorkspace,now time.Time) bool {
 if _,ok:=replayAssignments(w.AssignmentHistory,w.OpenedAt,now);!ok{return false}
 for _,e:=range w.AssignmentHistory{
  if e.RequestRevision>w.Revision||!validCollectionKind(e.Kind){return false}
  r:=w.Reviews[e.RequestRevision-2]
  if r.Device!=e.Device||r.Finding!="follow_up_requested"||e.At.Before(r.At){return false}
 }
 return true
}

func actionAssignmentContext(w ClusterWorkspace,f FollowupRow,r ReadinessRequirement,a WorkspaceAction) string {
 b,err:=json.Marshal(struct{ Evidence string; Requirement ReadinessRequirement; Action WorkspaceAction }{evidenceContext(w,f),r,a})
 if err!=nil{return ""}
 sum:=sha256.Sum256(b);return hex.EncodeToString(sum[:])
}

// The owner suggestion is an existing matching acknowledgement label only.
// No technician directory or availability assertion is inferred.
func ReviewAssignments(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time) AssignmentReport {
 invalid:=AssignmentReport{Status:"invalid_context",Rows:[]AssignmentRow{},Active:[]RetainedAssignment{},History:[]AssignmentEvent{},Limitation:"Lab administrator recorded action ownership labels only, not authenticated technician assignments or capacity estimates. Suggestions reuse matching acknowledgement labels. Assignments require a current review-first action and exact context. Retained stale, deferred and no-longer-pending assignments may be released. No automatic execution or repair."}
 r:=ReviewInvestigationReadiness(w,f,t,now)
 p:=planReadinessActions(r,WorkspaceReviewLimit*CollectionAdviceLimit+CollectionHistoryLimit)
 ack:=reviewAccountability(w,f,now,WorkspaceReviewLimit)
 if p.Status=="invalid_context"||p.Omitted!=0||(ack.Status!="review_available"&&ack.Status!="no_followup_requests"){return invalid}
 active,ok:=replayAssignments(w.AssignmentHistory,w.OpenedAt,now);if !ok{return invalid}
 byDevice:=map[string]AccountabilityRow{};for _,v:=range ack.Rows{byDevice[v.Device]=v}
 requirements:=map[assignmentKey]ReadinessRequirement{};for _,v:=range r.Items{requirements[assignmentKey{v.Device,v.RequestRevision,v.Kind}]=v}
 statuses:=map[assignmentKey]string{}
 out:=invalid;out.Status="review_available";out.Revision=len(w.AssignmentHistory);out.History=append(out.History,w.AssignmentHistory...)
 for _,a:=range p.Items{
  k:=assignmentKey{a.Device,a.RequestRevision,a.Kind}
  v,ok:=requirements[k];if !ok{return invalid}
  row:=followupRowForDevice(f,a.Device)
  if row.Device!=a.Device||row.RequestRevision!=a.RequestRevision{return invalid}
  x:=AssignmentRow{WorkspaceAction:a,Context:actionAssignmentContext(w,row,v,a),AssignmentStatus:"unassigned"}
  if x.Context==""{return invalid}
  if a.Status=="review_first"&&row.Status!="device_unavailable"{
   if q:=byDevice[a.Device];q.Current!=nil&&q.Status=="acknowledged"&&q.RequestRevision==a.RequestRevision{x.SuggestedOwner=q.Current.Owner}
  }
  if old,ok:=active[k];ok{
   x.AssignmentStatus="review_required"
   if a.Status=="review_first"&&row.Status!="device_unavailable"&&old.Context==x.Context{x.AssignmentStatus="current";copy:=old;x.Current=&copy}
   statuses[k]=x.AssignmentStatus
  }
  if len(out.Rows)<WorkspaceActionLimit{out.Rows=append(out.Rows,x)}else{out.Omitted++}
 }
 for k,e:=range active{
  status:=statuses[k];if status==""{status="no_current_pending_action"}
  if status=="current"{out.Current++}else{out.ReviewRequired++}
  out.Active=append(out.Active,RetainedAssignment{e,status})
 }
 sort.Slice(out.Active,func(i,j int)bool{return out.Active[i].Revision<out.Active[j].Revision})
 if len(p.Items)==0{out.Status="no_pending_actions"}
 return out
}

func ChangeAssignment(w ClusterWorkspace,f FollowupReport,t CollectionTracking,in AssignmentRequest,now time.Time)(ClusterWorkspace,int){
 if !assignmentPayload(in)||!validCollectionKind(in.Kind){return w,422}
 report:=ReviewAssignments(w,f,t,now)
 if report.Status=="invalid_context"||in.ExpectedRevision!=report.Revision{return w,409}
 if in.Action=="assign"{
  allowed:=false
  for _,r:=range report.Rows{
   if r.Device==in.Device&&r.RequestRevision==in.RequestRevision&&r.Kind==in.Kind&&r.Context==in.Context&&r.Status=="review_first"&&followupRowForDevice(f,r.Device).Status!="device_unavailable"{allowed=true}
  }
  if !allowed{return w,409}
 }
 history,code:=appendAssignment(w.AssignmentHistory,in,w.OpenedAt,now)
 if code!=200{return w,code}
 next:=w;next.AssignmentHistory=history
 if !ValidWorkspace(next,now){return w,409}
 return next,200
}
