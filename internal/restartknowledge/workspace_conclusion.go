package restartknowledge

import "time"

// ReviewDiagnosticConclusion recomputes from server-validated current
// projections. It does not consume caller-submitted conclusions.
func ReviewDiagnosticConclusion(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time) DiagnosticConclusion {
 invalid:=ConcludeDiagnosticReview(ConclusionFacts{Requests:-1})
 outcomes:=SummarizeFleetOutcomes([]OutcomeInput{{Workspace:w,Followups:f}},now)
 if (outcomes.Status!="review_available"&&outcomes.Status!="no_followup_requests")||len(outcomes.Workspaces)!=1{return invalid}
 o:=outcomes.Workspaces[0].OutcomeCounts
 if !validEscalationCounts(o,WorkspaceReviewLimit){return invalid}
 r:=ReviewInvestigationReadiness(w,f,t,now)
 e:=ReviewExecution(w,f,t,now)
 v:=ReviewResolutionTracking(w,f,t,now)
 if r.Status=="invalid_context"||e.Status=="invalid_context"||e.ConflictReview==nil||e.ConflictReview.Status=="invalid_context"||v.Status=="invalid_context"{return invalid}
 c:=e.ConflictReview
 facts:=ConclusionFacts{
  Requests:o.Requests,Requirements:r.Total,Supported:r.Supported,Pending:r.Pending,
  Historical:c.Historical,Targeted:c.Total,NoTargeted:c.NoTargetedReview,Omitted:c.Omitted,
  ResolutionCurrent:v.Current,LaterCode:o.LaterCode,LivePersistent:o.LivePersistent,RetainedPersistent:o.RetainedPersistent,
  MaintenanceGap:o.TaskUnavailable+o.InvalidAction+o.LiveUnavailable+o.RetainedUnavailable,
  SignatureGap:o.SignatureGap,ObservationPending:o.LivePending+o.RetainedPending,NoAction:o.NoAction,
  Quiet:o.LiveQuiet+o.RetainedQuiet,CodeAbsent:o.NoCodeUnverified,
 }
 for _,row:=range e.Rows{if row.FindingAt!=nil&&row.Comparison!=nil{facts.Findings++}}
 if v.Omitted!=c.Omitted||len(v.Rows)+c.Omitted!=c.Total{return invalid}
 current:=0
 for _,row:=range v.Rows{
  if row.Progress==nil{continue}
  current++
  if row.Stage=="review_complete_reported"{facts.ResolutionComplete++}
  if row.RevisedComparison!=nil{
   switch row.RevisedComparison.Status{
   case "bounded_evidence_available","bounded_absence_consistent_unverified","current_evidence_available_recheck","current_marker_difference_review":facts.RevisedEvidence++
   }
  }
 }
 if current!=v.Current{return invalid}
 return ConcludeDiagnosticReview(facts)
}
