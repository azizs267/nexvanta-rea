package restartknowledge

import (
 "testing"
 "time"
)

func TestWorkspaceGapDisposition(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 report:=ReviewWorkspaceDiagnosticReport(w,f,ReviewCollectionTracking(w,f,n),n)
 e:=EmptySelectedHypothesisEvidence("native",159,"eligible_same_source_snapshot_unavailable")
 report.Endpoints[0].SelectedHypothesis=&e
 r:=ReviewGapDispositions(w,f,report,n)
 if r.Status!="review_available"||r.Total!=1||r.Pending!=1||r.Rows[0].Age.Due{t.Fatal(r)}
 target:=r.Rows[0].GapDispositionTarget
 next,c:=ChangeGapDisposition(w,f,report,GapDispositionRequest{0,target,"followup_required"},n)
 if c!=200||len(w.GapDispositionHistory)!=0{t.Fatal(c,next)}
 r=ReviewGapDispositions(next,f,report,n)
 if r.DecisionCounts==nil||r.DecisionCounts.Aging.Due()!=0||r.DecisionCounts.Followup!=1||r.DecisionCounts.History!=1||r.Current!=1||r.Total!=1||r.Pending!=0{t.Fatal(r)}
 f.Rows[0].EvidenceGeneration="fresh"
 report=ReviewWorkspaceDiagnosticReport(next,f,ReviewCollectionTracking(next,f,n),n)
 report.Endpoints[0].SelectedHypothesis=&e
 r=ReviewGapDispositions(next,f,report,n)
 if r.DecisionCounts==nil||r.DecisionCounts.Followup!=0||r.DecisionCounts.Aging.ChangedContext!=1||!r.Rows[0].Age.Due||r.DecisionCounts.Noncurrent!=1||r.Current!=0||r.Pending!=1||len(r.Noncurrent)!=1||r.Rows[0].Context==target.Context{t.Fatal(r)}
 if _,c=ChangeGapDisposition(next,f,report,GapDispositionRequest{1,target,"reviewed_gap"},n);c!=409{t.Fatal(c)}
}
