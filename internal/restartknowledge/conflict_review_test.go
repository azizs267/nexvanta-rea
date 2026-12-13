package restartknowledge

import (
 "encoding/json"
 "testing"
 "time"
)

func TestDiagnosticConflictReview(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC)
 base:=FindingObservation{"selected_code_references_available",n.Add(-10*time.Minute),n.Add(-4*time.Minute),n.Add(-time.Minute),1}
 makeFinding:=func(id int,finding string,obs FindingObservation,comparable bool)ConflictFinding{
  at:=n.Add(-2*time.Minute);return ConflictFinding{id,finding,at,CompareReportedFinding(finding,at,comparable,obs,n)}
 }
 gap:=base;gap.Status="association_unresolved";gap.MatchingBoots=0
 absent:=base;absent.Status="selected_code_not_observed_unverified";absent.MatchingBoots=0
 wait:=FindingObservation{Status:"awaiting_eligible_snapshot"}
 invalid:=base;invalid.MatchingBoots=0
 items:=[]ConflictFinding{makeFinding(1,"no_relevant_marker_reported",base,true),makeFinding(2,"evidence_reviewed",gap,true),makeFinding(3,"evidence_gap",base,true),makeFinding(4,"evidence_gap",wait,true),makeFinding(5,"evidence_reviewed",FindingObservation{Status:"manual_review_required"},true),makeFinding(6,"evidence_reviewed",base,false),makeFinding(7,"no_relevant_marker_reported",absent,true),makeFinding(8,"evidence_reviewed",invalid,true)}
 r:=ReviewDiagnosticConflicts(items,n)
 if r.Status!="review_available"||r.Total!=6||r.Historical!=1||r.NoTargetedReview!=1||r.Omitted!=0{t.Fatal(r)}
 for i,k:=range []string{"validate_comparison_context","resolve_association","reconcile_marker_scope","recheck_reported_gap","review_snapshot_coverage","review_authorized_evidence"}{if r.Items[i].Kind!=k{t.Fatal(r.Items)}}
 if r.Items[2].Timing!="received_after_report"{t.Fatal(r.Items[2])}
 for i,j:=0,len(items)-1;i<j;i,j=i+1,j-1{items[i],items[j]=items[j],items[i]}
 a,_:=json.Marshal(r);b,_:=json.Marshal(ReviewDiagnosticConflicts(items,n));if string(a)!=string(b){t.Fatal(string(a),string(b))}
 for _,tc:=range []struct{name string;change func(*ConflictFinding)}{
  {"unknown comparison",func(v *ConflictFinding){v.Comparison.Status="fixed"}},
  {"wrong finding",func(v *ConflictFinding){v.Finding="evidence_reviewed"}},
  {"wrong observation",func(v *ConflictFinding){v.Comparison.Observation="unavailable"}},
  {"wrong timing",func(v *ConflictFinding){v.Comparison.Timing="not_established"}},
  {"future report",func(v *ConflictFinding){v.ReportedAt=n.Add(time.Second)}},
  {"invalid revision",func(v *ConflictFinding){v.AssignmentRevision=0}},
 }{t.Run(tc.name,func(t *testing.T){v:=makeFinding(1,"no_relevant_marker_reported",base,true);tc.change(&v);r:=ReviewDiagnosticConflicts([]ConflictFinding{v},n);if r.Status!="invalid_context"||len(r.Items)!=0{t.Fatal(r)}})}
 v:=makeFinding(1,"no_relevant_marker_reported",base,true);if r:=ReviewDiagnosticConflicts([]ConflictFinding{v,v},n);r.Status!="invalid_context"{t.Fatal(r)}
 if r:=ReviewDiagnosticConflicts(nil,n);r.Status!="no_targeted_reviews"{t.Fatal(r)}
}

func TestConflictReviewLimit(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC);items:=[]ConflictFinding{}
 for i:=1;i<=40;i++{at:=n.Add(-time.Duration(i)*time.Second);items=append(items,ConflictFinding{i,"evidence_gap",at,CompareReportedFinding("evidence_gap",at,true,FindingObservation{Status:"awaiting_eligible_snapshot"},n)})}
 r:=ReviewDiagnosticConflicts(items,n);if r.Total!=40||r.Omitted!=8||len(r.Items)!=32||r.Items[0].AssignmentRevision!=40{t.Fatal(r)}
}
