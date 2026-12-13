package restartknowledge

import (
 "fmt"
 "testing"
 "time"
)

func TestWorkspaceEscalation(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:=func(i int)string{return fmt.Sprintf("00000000-0000-0000-0000-%012d",i)}
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n.Add(-time.Hour),Revision:5,Reviews:[]WorkspaceReview{{2,n.Add(-40*time.Minute),id(2),"follow_up_requested"},{3,n.Add(-30*time.Minute),id(1),"follow_up_requested"},{4,n.Add(-20*time.Minute),id(3),"follow_up_requested"},{5,n.Add(-10*time.Minute),id(3),"follow_up_requested"}}}
 at:=n.Add(-5*time.Minute)
 tasks:=[]FollowupTask{{Device:id(1),Status:"task_not_retained"},{Device:id(2),Status:"task_not_retained"},{Device:id(3),Status:"task_available",TaskID:id(4),Stage:"awaiting_reassessment",Revision:3,LastActivity:at,Reassessment:"signal_persists",Action:&FollowupAction{At:at,Revision:3,Outcome:"signal_persists"}}}
 f:=ReviewFollowups(w,tasks,n)
 f.Rows[2].SignatureReview=&FollowupSignatureReview{Status:"later_cluster_code_observed",MatchingObservations:1}
 r:=ReviewWorkspaceEscalation(w,f,n)
 if r.Status!="review_available"||r.Total!=3||r.Omitted!=0||len(r.Items)!=3||r.Items[0].Device!=id(3)||r.Items[0].RequestRevision!=5||r.Items[0].Priority!="later_numeric_code"||len(r.Items[0].Reasons)!=2||r.Items[1].Device!=id(2)||r.Items[2].Device!=id(1){t.Fatal(r)}
 for _,tc:=range []struct{name string;mutate func(*FollowupReport)}{
  {"wrong request",func(v *FollowupReport){v.Rows[0].RequestRevision++}},
  {"duplicate row",func(v *FollowupReport){v.Rows[1]=v.Rows[0]}},
  {"invalid signature",func(v *FollowupReport){v.Rows[2].SignatureReview=&FollowupSignatureReview{Status:"later_cluster_code_observed"}}},
  {"invalid status",func(v *FollowupReport){v.Status="invalid_input"}},
 }{t.Run(tc.name,func(t *testing.T){v:=f;v.Rows=append([]FollowupRow{},f.Rows...);tc.mutate(&v);q:=ReviewWorkspaceEscalation(w,v,n);if q.Status!="invalid_outcome_context"||q.Total!=0||len(q.Items)!=0{t.Fatal(q)}})}
}

func TestWorkspaceEscalationLimit(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 w:=ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n,Revision:1}
 tasks:=[]FollowupTask{}
 for i:=25;i>=1;i--{id:=fmt.Sprintf("00000000-0000-0000-0000-%012d",i);w.Revision++;w.Reviews=append(w.Reviews,WorkspaceReview{w.Revision,n,id,"follow_up_requested"});tasks=append(tasks,FollowupTask{Device:id,Status:"task_not_retained"})}
 r:=ReviewWorkspaceEscalation(w,ReviewFollowups(w,tasks,n),n)
 if r.Total!=25||r.Omitted!=5||len(r.Items)!=20||r.Items[0].Device!="00000000-0000-0000-0000-000000000001"||r.Items[19].Device!="00000000-0000-0000-0000-000000000020"{t.Fatal(r)}
 w.Reviews=nil;w.Revision=1
 if q:=ReviewWorkspaceEscalation(w,ReviewFollowups(w,nil,n),n);q.Status!="no_followup_requests"||q.Items==nil||len(q.Items)!=0{t.Fatal(q)}
}
