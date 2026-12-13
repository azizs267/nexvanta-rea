package restartknowledge

import (
 "testing"
 "time"
)

func TestExecutionFindingComparison(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC);opened:=n.Add(-5*time.Minute);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:opened,Revision:2,Reviews:[]WorkspaceReview{{2,opened,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},opened)
 tr:=ReviewCollectionTracking(w,f,opened);a:=ReviewAssignments(w,f,tr,opened).Rows[0]
 w,c:=ChangeAssignment(w,f,tr,AssignmentRequest{0,"assign",id,2,"refresh_system",a.Context,"team-1"},opened);if c!=200{t.Fatal(c)}
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{0,1,"start",""},opened);if c!=200{t.Fatal(c)}
 findingAt:=opened.Add(time.Minute)
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{1,1,"report_finding","no_relevant_marker_reported"},findingAt);if c!=200{t.Fatal(c)}
 r:=ReviewExecution(w,f,tr,findingAt);if r.Rows[0].Comparison==nil||r.Rows[0].Comparison.Status!="insufficient_independent_evidence"{t.Fatal(r)}
 ack:=ReviewAccountability(w,f,findingAt).Rows[0]
 w,c=ChangeCollectionTracking(w,f,CollectionRequest{0,"request",0,id,2,"refresh_system",ack.EvidenceContext},opened.Add(2*time.Minute));if c!=200{t.Fatal(c)}
 f.Rows[0].EvidenceGeneration="fresh"
 tr=ReviewCollectionTracking(w,f,n);at:=n.Add(-time.Minute)
 tr.Items[0].ReceiptReview=&CollectionReceiptReview{Status:"post_request_snapshot_available",CollectedAt:&at,ReceivedAt:&n}
 tr.Items[0].EvidenceValidation=&CollectionEvidenceReview{Status:"selected_code_references_available",Code:159,MatchingBoots:1}
 r=ReviewExecution(w,f,tr,n)
 if r.ConflictReview==nil||r.ConflictReview.Total!=1||r.ConflictReview.Items[0].Kind!="reconcile_marker_scope"||r.ConflictReview.Items[0].Timing!="received_after_report"{t.Fatal(r.ConflictReview)}
 row:=r.Rows[0]
 if row.FindingAt==nil||!row.FindingAt.Equal(findingAt)||row.Comparison==nil||row.Comparison.Status!="current_marker_difference_review"||row.Comparison.Timing!="received_after_report"||row.AssignmentStatus!="no_current_pending_action"{t.Fatal(r)}
 w,c=ChangeAssignment(w,f,tr,AssignmentRequest{1,"release",id,2,"refresh_system",a.Context,"team-1"},n);if c!=200{t.Fatal(c)}
 r=ReviewExecution(w,f,tr,n)
 if r.Rows[0].Comparison==nil||r.Rows[0].Comparison.Status!="historical_finding"{t.Fatal(r)}
 if r.ConflictReview==nil||r.ConflictReview.Total!=0||r.ConflictReview.Historical!=1{t.Fatal(r.ConflictReview)}
}
