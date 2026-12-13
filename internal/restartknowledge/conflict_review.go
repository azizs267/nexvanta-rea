package restartknowledge

import (
 "sort"
 "time"
)

const ConflictReviewLimit = 32
const conflictInputLimit = 192

type ConflictFinding struct {
 AssignmentRevision int
 Finding string
 ReportedAt time.Time
 Comparison FindingComparison
}

type ConflictReviewItem struct {
 AssignmentRevision int `json:"assignment_revision"`
 Finding string `json:"reported_finding"`
 ReportedAt time.Time `json:"reported_at"`
 ComparisonStatus string `json:"comparison_status"`
 Timing string `json:"timing"`
 Kind string `json:"review_kind"`
 Check string `json:"check"`
 rank int
}

type ConflictReviewReport struct {
 Status string `json:"status"`
 Total int `json:"pending_reviews"`
 Omitted int `json:"omitted_reviews"`
 Historical int `json:"historical_findings"`
 NoTargetedReview int `json:"no_targeted_review"`
 Items []ConflictReviewItem `json:"items"`
 Limitation string `json:"limitation"`
}

// ReviewDiagnosticConflicts prioritizes re-investigation, not adjudication.
// Its input is the latest server-generated comparison per assignment.
func ReviewDiagnosticConflicts(findings []ConflictFinding, now time.Time) ConflictReviewReport {
 invalid:=ConflictReviewReport{Status:"invalid_context",Items:[]ConflictReviewItem{},Limitation:"Read-only targeted review suggestions, not confirmed contradictions, severity, root cause, or verified repair. Historical assignments are excluded from the queue. Current observations may differ from the original evidence. No automatic execution or closure."}
 if now.IsZero()||len(findings)>conflictInputLimit{return invalid}
 out:=invalid;out.Status="no_targeted_reviews"
 seen:=map[int]bool{}
 for _,f:=range findings{
  if f.AssignmentRevision<1||f.AssignmentRevision>conflictInputLimit||seen[f.AssignmentRevision]||f.ReportedAt.IsZero()||f.ReportedAt.After(now){return invalid}
  seen[f.AssignmentRevision]=true
  switch f.Finding{case "evidence_reviewed","evidence_gap","association_conflict","no_relevant_marker_reported":default:return invalid}
  c:=f.Comparison
  timed:=c.Timing=="available_by_report"||c.Timing=="received_after_report"
  bounded:=c.Observation=="selected_code_references_available"||c.Observation=="selected_code_not_observed_unverified"
  a:=ConflictReviewItem{AssignmentRevision:f.AssignmentRevision,Finding:f.Finding,ReportedAt:f.ReportedAt.UTC(),ComparisonStatus:c.Status,Timing:c.Timing}
  switch c.Status{
  case "historical_finding":
   if c.Timing!="not_established"||c.Observation!="not_evaluated"{return invalid};out.Historical++;continue
  case "invalid_context":
   if c.Timing!="not_established"||c.Observation!="not_evaluated"{return invalid}
   a.rank=0;a.Kind="validate_comparison_context";a.Check="Recheck evidence projection identity, timestamps and selected-code counts before interpretation."
  case "current_association_gap_consistent":
   if !timed||c.Observation!="association_unresolved"||(f.Finding!="association_conflict"&&f.Finding!="evidence_gap"){return invalid}
   a.rank=1;a.Kind="resolve_association";a.Check="Review original boot boundaries and numeric marker identity; do not infer a cause from unresolved associations."
  case "current_marker_difference_review":
   if !timed||c.Observation!="selected_code_references_available"||f.Finding!="no_relevant_marker_reported"{return invalid}
   a.rank=2;a.Kind="reconcile_marker_scope";a.Check="Compare the selected-code records, original timestamps and the reported review scope. Later evidence is not proof of an earlier contradiction."
  case "current_evidence_available_recheck":
   if !timed||!bounded||(f.Finding!="association_conflict"&&f.Finding!="evidence_gap"){return invalid}
   a.rank=3;a.Kind="recheck_reported_gap";a.Check="Revisit the earlier gap or conflict against current authorized evidence without declaring the original finding false."
  case "current_gap_consistent":
   if c.Timing!="not_established"||c.Observation!="awaiting_eligible_snapshot"||f.Finding!="evidence_gap"{return invalid}
   a.rank=4;a.Kind="review_snapshot_coverage";a.Check="Review missing or non-post-request System coverage; do not infer recovery."
  case "insufficient_independent_evidence":
   if c.Observation=="association_unresolved"{
    if !timed||(f.Finding!="evidence_reviewed"&&f.Finding!="no_relevant_marker_reported"){return invalid}
    a.rank=1;a.Kind="resolve_association";a.Check="Resolve current boot or marker associations before assessing the reported finding."
   }else{
    if c.Timing!="not_established"{return invalid}
    switch c.Observation{
    case "validation_unavailable":a.rank=0;a.Kind="validate_comparison_context";a.Check="Review missing or inconsistent evidence validation."
    case "awaiting_eligible_snapshot":a.rank=4;a.Kind="review_snapshot_coverage";a.Check="Review whether eligible post-request System coverage is available."
    case "manual_review_required","unavailable":a.rank=5;a.Kind="review_authorized_evidence";a.Check="Review the required authorized evidence manually; independent support is unavailable."
    default:return invalid
    }
   }
  case "bounded_evidence_available":
   if !timed||!bounded||f.Finding!="evidence_reviewed"{return invalid};out.NoTargetedReview++;continue
  case "bounded_absence_consistent_unverified":
   if !timed||c.Observation!="selected_code_not_observed_unverified"||f.Finding!="no_relevant_marker_reported"{return invalid};out.NoTargetedReview++;continue
  default:return invalid
  }
  out.Items=append(out.Items,a)
 }
 sort.Slice(out.Items,func(i,j int)bool{a,b:=out.Items[i],out.Items[j];if a.rank!=b.rank{return a.rank<b.rank};if !a.ReportedAt.Equal(b.ReportedAt){return a.ReportedAt.Before(b.ReportedAt)};return a.AssignmentRevision<b.AssignmentRevision})
 out.Total=len(out.Items)
 if out.Total>0{out.Status="review_available"}
 if out.Total>ConflictReviewLimit{out.Omitted=out.Total-ConflictReviewLimit;out.Items=out.Items[:ConflictReviewLimit]}
 return out
}
