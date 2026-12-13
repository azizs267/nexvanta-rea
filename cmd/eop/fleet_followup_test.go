package main

import (
 "bytes"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestWorkspaceFollowupContext(t *testing.T){
 n:=time.Now().UTC()
 a,b,c:=uuid(),uuid(),uuid()
 task:=restartHistoryFixture(n,"synthetic")
 wrong:=restartHistoryFixture(n,"native")
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n.Add(-3*time.Hour),Revision:5,Reviews:[]restartknowledge.WorkspaceReview{
  {Revision:2,At:n.Add(-2*time.Hour),Device:a,Finding:"follow_up_requested"},
  {Revision:3,At:n.Add(-90*time.Minute),Device:a,Finding:"follow_up_requested"},
  {Revision:4,At:n.Add(-90*time.Minute),Device:b,Finding:"follow_up_requested"},
  {Revision:5,At:n.Add(-90*time.Minute),Device:c,Finding:"follow_up_requested"},
 }}
 s:=State{Devices:map[string]Device{a:{ID:a,MaintenanceTasks:[]MaintenanceTask{task,wrong}},b:{ID:b,MaintenanceTasks:[]MaintenanceTask{wrong}},c:{ID:c,Disabled:true,MaintenanceTasks:[]MaintenanceTask{task}}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 report:=workspaceReport(s,sel,n)
 q:=report.Escalation
 if q==nil||q.Status!="review_available"||q.Total!=3||len(q.Items)!=3||q.Items[0].Priority!="task_or_rule_evidence_gap"{t.Fatal(q)}
 r:=report.Followups
 if r==nil||r.Status!="review_available"||r.Total!=3||r.Investigating!=1||r.Pending!=1||r.Unavailable!=1||r.LaterActivity!=1{t.Fatal(r)}
 for _,row:=range r.Rows{switch row.Device{case a:if row.TaskID!=task.ID||row.Requests!=2||!row.ActivityAfterRequest||row.ActionReview.Status!="no_post_request_action"{t.Fatal(row)};case b:if row.Status!="task_not_retained"||row.TaskID!=""{t.Fatal(row)};case c:if row.Status!="device_unavailable"||row.TaskID!=""{t.Fatal(row)}}}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Prioritized endpoint escalation review")||!strings.Contains(html.String(),"Coordinated maintenance follow-up")||!strings.Contains(html.String(),"/lab/maintenance-report/"+a){t.Fatal(e,html.String())}
 d:=s.Devices[a];d.MaintenanceTasks=append(d.MaintenanceTasks,task);s.Devices[a]=d
 r=workspaceReport(s,sel,n).Followups
 if r.Unavailable!=2||r.Investigating!=0||r.LaterActivity!=0{t.Fatal(r)}
}

func TestWorkspacePostRequestActionReview(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 task:=restartHistoryFixture(n,"synthetic")
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n.Add(-90*time.Hour),Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:n.Add(-80*time.Hour),Device:id,Finding:"follow_up_requested"}}}
 d:=Device{ID:id,MaintenanceTasks:[]MaintenanceTask{task}}
 s:=State{Devices:map[string]Device{id:d},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 report:=workspaceReport(s,sel,n)
 v:=report.Followups.Rows[0].ActionReview
 if v.Status!="no_signal_unverified"||v.Basis!="retained_operator_review"||v.ActionRevision!=3||v.ReviewedAt==nil{t.Fatal(v)}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Post-request action review")||!strings.Contains(html.String(),"retained_operator_review"){t.Fatal(e,html.String())}
 // A new request cannot inherit a previously reported action.
 w.Reviews[0].At=n.Add(-3*time.Hour);s.ClusterWorkspaces[0]=w
 task.History=append([]MaintenanceEvent{},task.History[:3]...)
 at:=n.Add(-2*time.Hour);task.History[2].At=at;task.ActionAt=&at;task.Revision=3;task.Stage="awaiting_reassessment"
 d.MaintenanceTasks=[]MaintenanceTask{task};s.Devices[id]=d
 v=workspaceReport(s,sel,n).Followups.Rows[0].ActionReview
 if v.Status!="evidence_unavailable"||v.Basis!="current_rule_reassessment"||v.ReviewedAt!=nil{t.Fatal(v)}
 eventAt:=n.Add(-10*time.Minute);e:=unclean(2,eventAt)
 d.Reliability=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,eventAt),e},false},n}
 s.Devices[id]=d
 v=workspaceReport(s,sel,n).Followups.Rows[0].ActionReview
 if v.Status!="observation_pending"||v.Outcome!="awaiting_post_action_window"{t.Fatal(v)}
}
