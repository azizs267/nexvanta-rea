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
 r:=report.Followups
 if r==nil||r.Status!="review_available"||r.Total!=3||r.Investigating!=1||r.Pending!=1||r.Unavailable!=1||r.LaterActivity!=1{t.Fatal(r)}
 for _,row:=range r.Rows{switch row.Device{case a:if row.TaskID!=task.ID||row.Requests!=2||!row.ActivityAfterRequest{t.Fatal(row)};case b:if row.Status!="task_not_retained"||row.TaskID!=""{t.Fatal(row)};case c:if row.Status!="device_unavailable"||row.TaskID!=""{t.Fatal(row)}}}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Coordinated maintenance follow-up")||!strings.Contains(html.String(),"/lab/maintenance-report/"+a){t.Fatal(e,html.String())}
 d:=s.Devices[a];d.MaintenanceTasks=append(d.MaintenanceTasks,task);s.Devices[a]=d
 r=workspaceReport(s,sel,n).Followups
 if r.Unavailable!=2||r.Investigating!=0||r.LaterActivity!=0{t.Fatal(r)}
}
