package restartknowledge

import (
 "sort"
 "time"
)

// FollowupTask is current same-device, same-source restart-task context.
// The caller validates task history; this is not a persisted task assignment.
type FollowupTask struct {
 Device string
 Status string
 TaskID string
 Stage string
 Revision int
 LastActivity time.Time
 Reassessment string
 Action *FollowupAction
}

type FollowupRow struct {
 EvidenceGeneration string `json:"-"`
 Device string `json:"device_id"`
 RequestedAt time.Time `json:"requested_at"`
 RequestRevision int `json:"request_revision"`
 Requests int `json:"retained_requests"`
 Status string `json:"status"`
 TaskID string `json:"task_id,omitempty"`
 TaskRevision int `json:"task_revision,omitempty"`
 Stage string `json:"task_stage,omitempty"`
 Reassessment string `json:"reassessment,omitempty"`
 ActivityAfterRequest bool `json:"activity_after_request"`
 ActionReview FollowupActionReview `json:"action_review"`
 SignatureReview *FollowupSignatureReview `json:"signature_review,omitempty"`
}

type FollowupReport struct {
 Status string `json:"status"`
 Total int `json:"distinct_requested_devices"`
 Pending int `json:"pending_task_devices"`
 Assigned int `json:"assigned_devices"`
 Investigating int `json:"investigating_devices"`
 Awaiting int `json:"awaiting_reassessment_devices"`
 Unavailable int `json:"unavailable_devices"`
 LaterActivity int `json:"devices_with_later_task_activity"`
 Rows []FollowupRow `json:"rows"`
 Limitation string `json:"limitation"`
}

// ReviewFollowups consolidates the latest request per device, without
// treating an existing restart task as a code-specific assignment or repair.
func ReviewFollowups(w ClusterWorkspace, tasks []FollowupTask, now time.Time) FollowupReport {
 out:=FollowupReport{Status:"invalid_input",Rows:[]FollowupRow{},Limitation:"Read-only same-device, same-source restart-task context. Latest retained follow-up request per device; existing tasks may predate requests. Task activity is not proof of a response to this request, code-specific assignment, execution or repair. No task is created or closed."}
 if !ValidWorkspace(w,now)||len(tasks)>WorkspaceReviewLimit{return out}
 requests:=map[string]FollowupRow{}
 for _,r:=range w.Reviews{
  if r.Finding!="follow_up_requested"{continue}
  v:=requests[r.Device];v.Device=r.Device;v.RequestedAt=r.At;v.RequestRevision=r.Revision;v.Requests++;requests[r.Device]=v
 }
 byDevice:=map[string]FollowupTask{}
 for _,t:=range tasks{
  if _,ok:=requests[t.Device];!ok{return out}
  if _,ok:=byDevice[t.Device];ok{return out}
  switch t.Status{
  case "task_available":
   if !workspaceDeviceID.MatchString(t.TaskID)||t.Revision<0||t.Revision>32||t.LastActivity.IsZero()||t.LastActivity.After(now){return out}
   switch t.Stage{
   case "proposed":if t.Revision!=0{return out}
   case "assigned","investigating","awaiting_reassessment":if t.Revision==0{return out}
   default:return out
   }
   if t.Stage=="awaiting_reassessment"{
    switch t.Reassessment{case "signal_persists","no_current_signal_unverified","evidence_unavailable","awaiting_post_action_observation","awaiting_post_action_window","insufficient_post_action_coverage":default:return out}
   }else if t.Reassessment!="not_awaiting"{return out}
  case "task_not_retained","device_unavailable","history_invalid":
   if t.TaskID!=""||t.Stage!=""||t.Revision!=0||!t.LastActivity.IsZero()||t.Reassessment!=""{return out}
  default:return out
  }
  byDevice[t.Device]=t
 }
 if len(byDevice)!=len(requests){return out}
 for id,r:=range requests{
  t:=byDevice[id];r.Status=t.Status
  r.ActionReview=ReviewFollowupAction(t,r.RequestedAt,now)
  if t.Status=="task_available"{
   r.TaskID=t.TaskID;r.TaskRevision=t.Revision;r.Stage=t.Stage;r.Reassessment=t.Reassessment
   r.ActivityAfterRequest=t.LastActivity.After(r.RequestedAt)
   if r.ActivityAfterRequest{out.LaterActivity++}
   switch t.Stage{case "proposed":out.Pending++;case "assigned":out.Assigned++;case "investigating":out.Investigating++;case "awaiting_reassessment":out.Awaiting++}
  }else if t.Status=="task_not_retained"{out.Pending++}else{out.Unavailable++}
  out.Rows=append(out.Rows,r)
 }
 sort.Slice(out.Rows,func(i,j int)bool{return out.Rows[i].Device<out.Rows[j].Device})
 out.Total=len(out.Rows);out.Status="review_available"
 if out.Total==0{out.Status="no_followup_requests"}
 return out
}
