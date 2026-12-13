package restartknowledge

import (
 "testing"
 "time"
)

func TestAcknowledgementLifecycle(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 r:=ReviewAccountability(w,f,n)
 if r.Status!="review_available"||r.Rows[0].Status!="unacknowledged"||r.Rows[0].Context!="task_or_rule_evidence_gap"{t.Fatal(r)}
 in:=AcknowledgeRequest{r.Rows[0].EvidenceContext,0,id,2,r.Rows[0].Context,"team-1"}
 next,code:=AcknowledgeEscalation(w,f,in,n)
 if code!=200||len(w.Acknowledgements)!=0||len(next.Acknowledgements)!=1{t.Fatal(code,next)}
 r=ReviewAccountability(next,f,n)
 if r.Revision!=1||r.Rows[0].Status!="acknowledged"||r.Rows[0].Current.Owner!="team-1"{t.Fatal(r)}
 for _,tc:=range []struct{name string;in AcknowledgeRequest;code int}{
  {"stale",in,409},
  {"duplicate",AcknowledgeRequest{in.EvidenceContext,1,id,2,in.Context,"team-1"},409},
  {"wrong request",AcknowledgeRequest{in.EvidenceContext,1,id,3,in.Context,"team-2"},409},
  {"wrong reason",AcknowledgeRequest{in.EvidenceContext,1,id,2,"action_not_reported","team-2"},409},
  {"bad owner",AcknowledgeRequest{in.EvidenceContext,1,id,2,in.Context,"team 2"},422},
  {"unknown reason",AcknowledgeRequest{in.EvidenceContext,1,id,2,"unknown","team-2"},422},
  {"duplicate reason",AcknowledgeRequest{in.EvidenceContext,1,id,2,in.Context+","+in.Context,"team-2"},422},
 }{t.Run(tc.name,func(t *testing.T){v,c:=AcknowledgeEscalation(next,f,tc.in,n);if c!=tc.code||len(v.Acknowledgements)!=1{t.Fatal(c,v)}})}
 in.ExpectedRevision=1;in.Owner="team-2"
 reassigned,c:=AcknowledgeEscalation(next,f,in,n)
 if c!=200||len(reassigned.Acknowledgements)!=2||ReviewAccountability(reassigned,f,n).Rows[0].Current.Owner!="team-2"{t.Fatal(c,reassigned)}
 task:=FollowupTask{Device:id,Status:"task_available",TaskID:id,Stage:"proposed",LastActivity:n,Reassessment:"not_awaiting"}
 changed:=ReviewFollowups(reassigned,[]FollowupTask{task},n)
 if r=ReviewAccountability(reassigned,changed,n);r.Rows[0].Status!="review_changed"||r.Rows[0].Current!=nil{t.Fatal(r)}
 newer:=reassigned;newer.Revision++;newer.Reviews=append(append([]WorkspaceReview{},newer.Reviews...),WorkspaceReview{3,n,id,"follow_up_requested"})
 f=ReviewFollowups(newer,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 if r=ReviewAccountability(newer,f,n);r.Rows[0].Status!="review_changed"||r.Rows[0].RequestRevision!=3||len(r.History)!=2{t.Fatal(r)}
 newer.Acknowledgements[0].RequestRevision=1
 if ValidWorkspace(newer,n)||ReviewAccountability(newer,f,n).Status!="invalid_context"{t.Fatal("invalid history accepted")}
}
