package main

import (
 "encoding/json"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

// Read existing restart task context only. Former cluster members may retain
// follow-up requests, but disabled or invalid endpoints disclose no task data.
func workspaceFollowupTask(s State,id,source string,now time.Time) restartknowledge.FollowupTask {
 out:=restartknowledge.FollowupTask{Device:id,Status:"device_unavailable"}
 d,ok:=s.Devices[id]
 if !ok||d.ID!=id||d.Disabled||!uuidRE.MatchString(id){return out}
 out.Status="history_invalid"
 if len(d.MaintenanceTasks)>maintenanceTaskLimit{return out}
 var task *MaintenanceTask
 for i:=range d.MaintenanceTasks{
  t:=&d.MaintenanceTasks[i]
  if t.Opening.Rule!="EW-RESTART"||t.Opening.SourceClass!=source{continue}
  if task!=nil{return out}
  task=t
 }
 if task==nil{out.Status="task_not_retained";return out}
 attempts,ok:=knowledgeAttempts(*task,now);if !ok{return out}
 for _,t:=range d.MaintenanceTasks{if t.ID==task.ID&&(t.Opening.Rule!="EW-RESTART"||t.Opening.SourceClass!=source){return out}}
 out.Status="task_available";out.TaskID=task.ID;out.Stage=task.Stage;out.Revision=task.Revision;out.LastActivity=task.OpenedAt
 if len(task.History)>0{out.LastActivity=task.History[len(task.History)-1].At}
 signals,coverage,_:=earlyWarningSignals(d,now)
 out.Reassessment=maintenanceReassessment(d,*task,signals,coverage,now)
 // The latest action, rather than arbitrary later task activity, gates review.
 if task.Stage=="awaiting_reassessment"&&task.ActionAt!=nil{
  out.Action=&restartknowledge.FollowupAction{At:*task.ActionAt,Revision:task.Revision,Outcome:out.Reassessment}
 }else if len(attempts)>0{
  a:=attempts[len(attempts)-1];reviewed:=a.ReviewedAt
  out.Action=&restartknowledge.FollowupAction{At:a.ActionAt,Revision:a.ActionRevision,ReviewedAt:&reviewed,Outcome:a.Outcome}
 }
 return out
}

func makeWorkspaceFollowups(s State,w restartknowledge.ClusterWorkspace,now time.Time) restartknowledge.FollowupReport{
 tasks:=[]restartknowledge.FollowupTask{}
 if restartknowledge.ValidWorkspace(w,now){
  seen:=map[string]bool{}
  for _,r:=range w.Reviews{
   if r.Finding!="follow_up_requested"||seen[r.Device]{continue}
   seen[r.Device]=true
   tasks=append(tasks,workspaceFollowupTask(s,r.Device,w.Source,now))
  }
 }
 out:=restartknowledge.ReviewFollowups(w,tasks,now)
 for i:=range out.Rows{
  row:=&out.Rows[i]
  row.SignatureReview=workspaceSignatureReview(s,w,*row,now)
  row.EvidenceGeneration=workspaceEvidenceGeneration(s,row.Device,w.Source,now)
 }
 return out
}

// Fingerprint only the eligible same-source System snapshot and its receipt.
// No raw diagnostic data or snapshot digest is exposed by FollowupRow.
func workspaceEvidenceGeneration(s State,id,source string,now time.Time) string {
 d,ok:=s.Devices[id]
 if !ok||d.Disabled||d.ID!=id||!uuidRE.MatchString(id)||d.Reliability==nil||managementDeviceCoverage(d,now)[1]!=source{return ""}
 b,e:=json.Marshal(d.Reliability)
 if e!=nil{return ""}
 return digest(b)
}
