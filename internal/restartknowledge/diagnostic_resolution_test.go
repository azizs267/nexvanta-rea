package restartknowledge

import (
 "testing"
 "time"
)

func TestResolutionTrackingContext(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 tr:=ReviewCollectionTracking(w,f,n)
 a:=ReviewAssignments(w,f,tr,n).Rows[0]
 w,c:=ChangeAssignment(w,f,tr,AssignmentRequest{0,"assign",id,2,"refresh_system",a.Context,"team-1"},n);if c!=200{t.Fatal(c)}
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{0,1,"start",""},n);if c!=200{t.Fatal(c)}
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{1,1,"report_finding","no_relevant_marker_reported"},n);if c!=200{t.Fatal(c)}
 r:=ReviewResolutionTracking(w,f,tr,n)
 if r.Status!="review_available"||len(r.Rows)!=1||r.Rows[0].FindingRevision!=2{t.Fatal(r)}
 target:=r.Rows[0].ResolutionTarget
 next,c:=ChangeResolutionTracking(w,f,tr,ResolutionRequest{0,target,"start",""},n);if c!=200||len(w.ResolutionHistory)!=0{t.Fatal(c,next)}
 next,c=ChangeResolutionTracking(next,f,tr,ResolutionRequest{1,target,"report_finding","evidence_reviewed"},n);if c!=200{t.Fatal(c)}
 next,c=ChangeResolutionTracking(next,f,tr,ResolutionRequest{2,target,"report_review_complete",""},n);if c!=200{t.Fatal(c)}
 r=ReviewResolutionTracking(next,f,tr,n)
 if r.Current!=1||r.Rows[0].Stage!="review_complete_reported"||r.Rows[0].RevisedComparison==nil||r.Rows[0].RevisedComparison.Status!="insufficient_independent_evidence"{t.Fatal(r)}
 conclusion:=ReviewDiagnosticConclusion(next,f,tr,n)
 if conclusion.Status!="diagnostic_review_required"||conclusion.Facts.Targeted!=1||conclusion.Facts.ResolutionComplete!=1||conclusion.Facts.RevisedEvidence!=0||conclusion.Facts.Pending!=1{t.Fatal(conclusion)}
 e:=ReviewExecution(next,f,tr,n)
 if e.ConflictReview.Total!=1||e.Rows[0].Progress.Finding!="no_relevant_marker_reported"{t.Fatal(e)}
 f.Rows[0].EvidenceGeneration="fresh";tr=ReviewCollectionTracking(next,f,n)
 r=ReviewResolutionTracking(next,f,tr,n)
 if r.Current!=0||r.Retained!=1||len(r.Rows)!=1||r.Rows[0].Context==target.Context{t.Fatal(r)}
 if _,c=ChangeResolutionTracking(next,f,tr,ResolutionRequest{3,target,"start",""},n);c!=409{t.Fatal(c)}
 conclusion=ReviewDiagnosticConclusion(next,f,tr,n)
 if conclusion.Status!="diagnostic_review_required"||conclusion.Facts.ResolutionCurrent!=0||conclusion.Facts.ResolutionComplete!=0||conclusion.Facts.Targeted!=1{t.Fatal(conclusion)}
}
