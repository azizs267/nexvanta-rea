package restartknowledge

import (
 "strings"
 "testing"
 "time"
)

func TestReviewFollowupAction(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 request:=n.Add(-time.Hour);action:=n.Add(-30*time.Minute);reviewed:=n.Add(-10*time.Minute)
 live:=FollowupTask{Status:"task_available",Stage:"awaiting_reassessment",Revision:3,LastActivity:action,Reassessment:"signal_persists",Action:&FollowupAction{action,3,nil,"signal_persists"}}
 historical:=FollowupTask{Status:"task_available",Stage:"investigating",Revision:4,LastActivity:reviewed,Reassessment:"not_awaiting",Action:&FollowupAction{action,3,&reviewed,"no_current_signal_unverified"}}
 for _,tc:=range []struct{name string;task FollowupTask;requested time.Time;status,basis string}{
  {"live persistence",live,request,"persistent_signal_observed","current_rule_reassessment"},
  {"retained quiet",historical,request,"no_signal_unverified","retained_operator_review"},
  {"tie",live,action,"no_post_request_action",""},
  {"old action later review",historical,action.Add(time.Second),"no_post_request_action",""},
  {"future request",live,n.Add(time.Second),"invalid_action_context",""},
  {"no task",FollowupTask{Status:"task_not_retained"},request,"task_context_unavailable",""},
  {"no action",FollowupTask{Status:"task_available",Stage:"investigating"},request,"no_reported_action",""},
  {"missing awaiting action",FollowupTask{Status:"task_available",Stage:"awaiting_reassessment"},request,"invalid_action_context",""},
 }{t.Run(tc.name,func(t *testing.T){v:=ReviewFollowupAction(tc.task,tc.requested,n);if v.Status!=tc.status||v.Basis!=tc.basis||v.Check==""{t.Fatal(v)};if tc.basis==""&&(v.ActionAt!=nil||v.ReviewedAt!=nil||v.Outcome!=""){t.Fatal(v)};if tc.basis=="retained_operator_review"&&(v.ReviewedAt==nil||!strings.Contains(v.Check,"not a current reassessment")){t.Fatal(v)}})}
 for _,tc:=range []struct{outcome,status string}{{"awaiting_post_action_window","observation_pending"},{"awaiting_post_action_observation","observation_pending"},{"insufficient_post_action_coverage","evidence_unavailable"},{"evidence_unavailable","evidence_unavailable"},{"no_current_signal_unverified","no_signal_unverified"},{"verified_fix","invalid_action_context"}}{t.Run(tc.outcome,func(t *testing.T){v:=live;a:=*v.Action;a.Outcome=tc.outcome;v.Action=&a;v.Reassessment=tc.outcome;if r:=ReviewFollowupAction(v,request,n);r.Status!=tc.status{t.Fatal(r)}})}
 for _,tc:=range []struct{name string;mutate func(*FollowupTask)}{
  {"mismatched outcome",func(v *FollowupTask){v.Reassessment="no_current_signal_unverified"}},
  {"wrong revision",func(v *FollowupTask){v.Action.Revision=2}},
  {"future action",func(v *FollowupTask){v.Action.At=n.Add(time.Second)}},
  {"wrong live stage",func(v *FollowupTask){v.Stage="investigating"}},
  {"wrong review time",func(v *FollowupTask){x:=n;v.Action.ReviewedAt=&x;v.Stage="investigating";v.Revision=4}},
 }{t.Run(tc.name,func(t *testing.T){v:=live;a:=*v.Action;v.Action=&a;tc.mutate(&v);if r:=ReviewFollowupAction(v,request,n);r.Status!="invalid_action_context"{t.Fatal(r)}})}
}

func TestFollowupActionIntegration(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001";at:=n.Add(-time.Minute)
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n.Add(-time.Hour),Revision:2,Reviews:[]WorkspaceReview{{2,n.Add(-30*time.Minute),id,"follow_up_requested"}}}
 task:=FollowupTask{Device:id,TaskID:id,Status:"task_available",Stage:"awaiting_reassessment",Revision:3,LastActivity:at,Reassessment:"awaiting_post_action_window",Action:&FollowupAction{at,3,nil,"awaiting_post_action_window"}}
 r:=ReviewFollowups(w,[]FollowupTask{task},n)
 if r.Status!="review_available"||r.Awaiting!=1||r.Rows[0].ActionReview.Status!="observation_pending"||r.Rows[0].ActionReview.ActionRevision!=3{t.Fatal(r)}
}
