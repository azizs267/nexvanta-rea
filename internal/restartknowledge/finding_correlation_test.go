package restartknowledge

import (
 "testing"
 "time"
)

func TestCompareReportedFinding(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC);reported:=n.Add(-2*time.Minute)
 base:=FindingObservation{"selected_code_references_available",n.Add(-10*time.Minute),n.Add(-4*time.Minute),n.Add(-3*time.Minute),1}
 for _,tc:=range []struct{name,finding string;comparable bool;change func(*FindingObservation);status,timing string}{
  {"marker difference","no_relevant_marker_reported",true,nil,"current_marker_difference_review","available_by_report"},
  {"later evidence","no_relevant_marker_reported",true,func(v *FindingObservation){v.ReceivedAt=n},"current_marker_difference_review","received_after_report"},
  {"bounded absence","no_relevant_marker_reported",true,func(v *FindingObservation){v.Status="selected_code_not_observed_unverified";v.MatchingBoots=0},"bounded_absence_consistent_unverified","available_by_report"},
  {"review not verified","evidence_reviewed",true,nil,"bounded_evidence_available","available_by_report"},
  {"gap recheck","evidence_gap",true,nil,"current_evidence_available_recheck","available_by_report"},
  {"conflict recheck","association_conflict",true,nil,"current_evidence_available_recheck","available_by_report"},
  {"unresolved association","association_conflict",true,func(v *FindingObservation){v.Status="association_unresolved";v.MatchingBoots=0},"current_association_gap_consistent","available_by_report"},
  {"no snapshot","evidence_gap",true,func(v *FindingObservation){v.Status="awaiting_eligible_snapshot"},"current_gap_consistent","not_established"},
  {"manual only","evidence_reviewed",true,func(v *FindingObservation){v.Status="manual_review_required"},"insufficient_independent_evidence","not_established"},
  {"historical","evidence_reviewed",false,nil,"historical_finding","not_established"},
  {"stale","evidence_reviewed",true,func(v *FindingObservation){v.OpenedAt=n.Add(-30*time.Minute);v.CollectedAt=n.Add(-20*time.Minute)},"invalid_context","not_established"},
  {"invalid counts","evidence_reviewed",true,func(v *FindingObservation){v.MatchingBoots=0},"invalid_context","not_established"},
  {"future receipt","evidence_reviewed",true,func(v *FindingObservation){v.ReceivedAt=n.Add(time.Second)},"invalid_context","not_established"},
  {"unknown finding","fixed",true,nil,"invalid_context","not_established"},
 }{t.Run(tc.name,func(t *testing.T){v:=base;if tc.change!=nil{tc.change(&v)};r:=CompareReportedFinding(tc.finding,reported,tc.comparable,v,n);if r.Status!=tc.status||r.Timing!=tc.timing||r.Check==""{t.Fatal(r)}})}
}
