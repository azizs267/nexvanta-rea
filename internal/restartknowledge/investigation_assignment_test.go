package restartknowledge

import (
 "testing"
 "time"
)

func TestAssignmentContextLifecycle(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 ack:=ReviewAccountability(w,f,n).Rows[0]
 w,c:=AcknowledgeEscalation(w,f,AcknowledgeRequest{ack.EvidenceContext,0,id,2,ack.Context,"team-1"},n);if c!=200{t.Fatal(c)}
 tr:=ReviewCollectionTracking(w,f,n);r:=ReviewAssignments(w,f,tr,n)
 if len(r.Rows)!=1||r.Rows[0].SuggestedOwner!="team-1"{t.Fatal(r)}
 in:=AssignmentRequest{0,"assign",id,2,"refresh_system",r.Rows[0].Context,"team-1"}
 next,c:=ChangeAssignment(w,f,tr,in,n);if c!=200||len(w.AssignmentHistory)!=0{t.Fatal(c,next)}
 r=ReviewAssignments(next,f,tr,n);if r.Current!=1||r.Rows[0].Current==nil{t.Fatal(r)}
 f.Rows[0].EvidenceGeneration="fresh"
 tr=ReviewCollectionTracking(next,f,n);r=ReviewAssignments(next,f,tr,n)
 if r.Current!=0||r.ReviewRequired!=1||len(r.Active)!=1||r.Active[0].Status!="no_current_pending_action"{t.Fatal(r)}
 in.ExpectedRevision=1
 if _,c=ChangeAssignment(next,f,tr,in,n);c!=409{t.Fatal(c)}
 in.Action="release"
 released,c:=ChangeAssignment(next,f,tr,in,n);if c!=200||len(ReviewAssignments(released,f,tr,n).Active)!=0{t.Fatal(c,released)}
}
