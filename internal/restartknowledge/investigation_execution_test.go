package restartknowledge

import (
 "testing"
 "time"
)

func TestExecutionCurrentContext(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 tr:=ReviewCollectionTracking(w,f,n)
 r:=ReviewAssignments(w,f,tr,n)
 next,c:=ChangeAssignment(w,f,tr,AssignmentRequest{0,"assign",id,2,"refresh_system",r.Rows[0].Context,"team-1"},n);if c!=200{t.Fatal(c)}
 if r:=ReviewExecution(next,f,tr,n);r.NotStarted!=1||r.Revision!=0{t.Fatal(r)}
 started,c:=ChangeExecution(next,f,tr,ExecutionRequest{0,1,"start",""},n);if c!=200||len(next.ExecutionHistory)!=0{t.Fatal(c)}
 reported,c:=ChangeExecution(started,f,tr,ExecutionRequest{1,1,"report_finding","evidence_reviewed"},n);if c!=200{t.Fatal(c)}
 completed,c:=ChangeExecution(reported,f,tr,ExecutionRequest{2,1,"report_review_complete",""},n);if c!=200{t.Fatal(c)}
 if r:=ReviewExecution(completed,f,tr,n);r.Complete!=1{t.Fatal(r)}
 if r:=ReviewInvestigationReadiness(completed,f,tr,n);r.Pending!=1{t.Fatal(r)}
 f.Rows[0].EvidenceGeneration="fresh";tr=ReviewCollectionTracking(started,f,n)
 if r:=ReviewExecution(started,f,tr,n);r.Started!=0||r.Retained!=1{t.Fatal(r)}
 if _,c:=ChangeExecution(started,f,tr,ExecutionRequest{1,1,"report_finding","evidence_reviewed"},n);c!=409{t.Fatal(c)}
}
