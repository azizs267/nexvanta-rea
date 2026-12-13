package restartknowledge

import "time"

// FindingObservation describes the latest independently projected collection
// evidence, not the evidence actually inspected by the reporting operator.
type FindingObservation struct {
 Status string
 OpenedAt time.Time
 CollectedAt time.Time
 ReceivedAt time.Time
 MatchingBoots int
}

type FindingComparison struct {
 Status string `json:"status"`
 Timing string `json:"timing"`
 Observation string `json:"observation"`
 Check string `json:"check"`
}

// CompareReportedFinding never verifies an operator action or failure onset.
func CompareReportedFinding(finding string, reported time.Time, comparable bool, observation FindingObservation, now time.Time) FindingComparison {
 out:=FindingComparison{Status:"invalid_context",Timing:"not_established",Observation:"not_evaluated",Check:"Review inconsistent finding context."}
 switch finding{case "evidence_reviewed","evidence_gap","association_conflict","no_relevant_marker_reported":default:return out}
 if reported.IsZero()||now.IsZero()||reported.After(now){return out}
 if !comparable{out.Status="historical_finding";out.Check="Retain historical finding without comparing it to a different request or released assignment.";return out}
 out.Status="insufficient_independent_evidence";out.Check="Obtain comparable authorized evidence; the reported finding is not independently established."
 switch observation.Status{
 case "unavailable","manual_review_required","awaiting_eligible_snapshot","validation_unavailable":
  out.Observation=observation.Status
  if finding=="evidence_gap"&&observation.Status=="awaiting_eligible_snapshot"{out.Status="current_gap_consistent";out.Check="An eligible snapshot is still missing or not post-request; the earlier reported gap is not independently verified."}
  return out
 case "selected_code_references_available","selected_code_not_observed_unverified","association_unresolved":
 default:out.Status="invalid_context";out.Check="Review unknown observation status.";return out
 }
 if observation.OpenedAt.IsZero()||!observation.CollectedAt.After(observation.OpenedAt)||observation.ReceivedAt.Before(observation.CollectedAt)||observation.ReceivedAt.After(now)||now.Sub(observation.CollectedAt)>15*time.Minute||observation.MatchingBoots<0||observation.MatchingBoots>32||(observation.Status=="selected_code_references_available")!=(observation.MatchingBoots>0){out.Status="invalid_context";out.Check="Review invalid snapshot timestamps or selected-code counts.";return out}
 out.Observation=observation.Status
 out.Timing="available_by_report"
 if observation.ReceivedAt.After(reported){out.Timing="received_after_report"}
 if observation.Status=="association_unresolved"{
  if finding=="association_conflict"||finding=="evidence_gap"{out.Status="current_association_gap_consistent";out.Check="Current boot or numeric marker associations remain unresolved; this does not verify the specific reported conflict."}
  return out
 }
 switch finding{
 case "evidence_reviewed":out.Status="bounded_evidence_available";out.Check="Current evidence is available for bounded review; operator inspection is not independently verified."
 case "evidence_gap","association_conflict":out.Status="current_evidence_available_recheck";out.Check="Current bounded evidence is available; recheck the reported gap or conflict without assuming it was false at report time."
 case "no_relevant_marker_reported":
  if observation.MatchingBoots>0{out.Status="current_marker_difference_review";out.Check="Selected-code references exist in the current dossier. Compare scope and timing with the reported finding; this is not proof of contradiction or a new failure."}else{out.Status="bounded_absence_consistent_unverified";out.Check="No selected code was observed in the bounded current dossier; this does not verify the report or recovery."}
 }
 return out
}
