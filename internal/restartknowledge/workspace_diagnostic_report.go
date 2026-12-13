package restartknowledge

import "time"

type DiagnosticReportEvidence struct {
 ReadinessRequirement
 Receipt *CollectionReceiptReview `json:"receipt,omitempty"`
 Validation *CollectionEvidenceReview `json:"validation,omitempty"`
}
type EndpointDiagnosticReport struct {
 EndpointDiagnosticSummary
 SelectedHypothesis *SelectedHypothesisEvidence `json:"selected_hypothesis_evidence,omitempty"`
 HypothesisConfirmation *HypothesisConfirmationReport `json:"hypothesis_confirmation,omitempty"`
 TaskStatus string `json:"task_context_status"`
 ActionReview FollowupActionReview `json:"maintenance_action_review"`
 SignatureReview *FollowupSignatureReview `json:"signature_review,omitempty"`
 Evidence []DiagnosticReportEvidence `json:"evidence_requirements"`
 Actions []WorkspaceAction `json:"recommended_actions"`
 Activities []ExecutionRow `json:"investigation_activities"`
 Resolutions []ResolutionRow `json:"targeted_reinvestigations"`
}
type WorkspaceDiagnosticReport struct {
 Status string `json:"status"`
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 AsOf time.Time `json:"as_of"`
 Conclusion DiagnosticConclusion `json:"conclusion"`
 Endpoints []EndpointDiagnosticReport `json:"endpoints"`
 Limitation string `json:"limitation"`
}

// ReviewWorkspaceDiagnosticReport uses current server projections only. It
// retains all bounded current endpoints and actions, not just queue samples.
func ReviewWorkspaceDiagnosticReport(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time) WorkspaceDiagnosticReport {
 invalid:=WorkspaceDiagnosticReport{Status:"invalid_context",Source:w.Source,Code:w.Code,AsOf:now.UTC(),Conclusion:ConcludeDiagnosticReview(ConclusionFacts{Requests:-1}),Endpoints:[]EndpointDiagnosticReport{},Limitation:"Current request per endpoint in this source/code workspace. Historical findings remain in the workspace conclusion and execution history. Evidence references and reported activity are not confirmed diagnosis, failure onset, technician execution or repair. Targeted re-investigation display omissions remain explicit."}
 c:=ReviewDiagnosticConclusion(w,f,t,now)
 if c.Status=="invalid_context"{return invalid}
 readiness:=ReviewInvestigationReadiness(w,f,t,now)
 execution:=ReviewExecution(w,f,t,now)
 resolution:=ReviewResolutionTracking(w,f,t,now)
 plan:=planReadinessActions(readiness,WorkspaceReviewLimit*CollectionAdviceLimit+CollectionHistoryLimit)
 if readiness.Status=="invalid_context"||execution.Status=="invalid_context"||resolution.Status=="invalid_context"||plan.Status=="invalid_context"||plan.Omitted!=0{return invalid}
 type endpoint struct{facts EndpointReportFacts; report EndpointDiagnosticReport}
 byDevice:=map[string]*endpoint{}
 for _,row:=range f.Rows{
  var o OutcomeCounts
  if !countOutcome(&o,row)||!validEscalationCounts(o,1){return invalid}
  facts:=ConclusionFacts{Requests:1,LaterCode:o.LaterCode,LivePersistent:o.LivePersistent,RetainedPersistent:o.RetainedPersistent,MaintenanceGap:o.TaskUnavailable+o.InvalidAction+o.LiveUnavailable+o.RetainedUnavailable,SignatureGap:o.SignatureGap,ObservationPending:o.LivePending+o.RetainedPending,NoAction:o.NoAction,Quiet:o.LiveQuiet+o.RetainedQuiet,CodeAbsent:o.NoCodeUnverified}
  byDevice[row.Device]=&endpoint{EndpointReportFacts{row.Device,row.RequestRevision,row.RequestedAt,facts},EndpointDiagnosticReport{TaskStatus:row.Status,ActionReview:row.ActionReview,SignatureReview:row.SignatureReview,Evidence:[]DiagnosticReportEvidence{},Actions:[]WorkspaceAction{},Activities:[]ExecutionRow{},Resolutions:[]ResolutionRow{}}}
 }
 collections:=map[int]TrackedCollection{}
 for _,row:=range t.Items{collections[row.CollectionID]=row}
 for _,row:=range readiness.Items{
  v:=byDevice[row.Device];if v==nil||v.facts.RequestRevision!=row.RequestRevision{return invalid}
  item:=DiagnosticReportEvidence{ReadinessRequirement:row}
  if row.CollectionID!=0{
   x,ok:=collections[row.CollectionID];if !ok||!x.CurrentRequest||x.Device!=row.Device||x.RequestRevision!=row.RequestRevision||x.Kind!=row.Kind{return invalid}
   item.Receipt=x.ReceiptReview;item.Validation=x.EvidenceValidation
  }
  v.report.Evidence=append(v.report.Evidence,item);v.facts.Facts.Requirements++
  if row.Status=="supported_for_bounded_review"{v.facts.Facts.Supported++}else{v.facts.Facts.Pending++}
 }
 for _,row:=range plan.Items{
  v:=byDevice[row.Device];if v==nil||v.facts.RequestRevision!=row.RequestRevision{return invalid}
  v.report.Actions=append(v.report.Actions,row)
 }
 targets:=map[int]ResolutionRow{}
 for _,row:=range resolution.Rows{targets[row.AssignmentRevision]=row}
 used:=map[int]bool{}
 historical:=0
 for _,row:=range execution.Rows{
  if row.Comparison!=nil&&row.Comparison.Status=="historical_finding"{historical++;continue}
  if row.AssignmentStatus=="released_or_reassigned"{continue}
  v:=byDevice[row.Assignment.Device]
  if v==nil||v.facts.RequestRevision!=row.Assignment.RequestRevision{
   if row.FindingAt!=nil||row.Comparison!=nil{return invalid};continue
  }
  v.report.Activities=append(v.report.Activities,row)
  if row.FindingAt==nil&&row.Comparison==nil{continue}
  if row.FindingAt==nil||row.Comparison==nil{return invalid}
  v.facts.Facts.Findings++
  review:=ReviewDiagnosticConflicts([]ConflictFinding{{AssignmentRevision:row.Assignment.Revision,Finding:row.Progress.Finding,ReportedAt:*row.FindingAt,Comparison:*row.Comparison}},now)
  if review.Status=="invalid_context"||review.Historical!=0{return invalid}
  v.facts.Facts.Targeted+=review.Total;v.facts.Facts.NoTargeted+=review.NoTargetedReview
  if review.Total==0{continue}
  target,ok:=targets[row.Assignment.Revision]
  if !ok{v.facts.Facts.Omitted++;continue}
  used[row.Assignment.Revision]=true
  v.report.Resolutions=append(v.report.Resolutions,target)
  if target.Progress!=nil{
   v.facts.Facts.ResolutionCurrent++
   if target.Stage=="review_complete_reported"{v.facts.Facts.ResolutionComplete++}
   if target.RevisedComparison!=nil{
    switch target.RevisedComparison.Status{
    case "bounded_evidence_available","bounded_absence_consistent_unverified","current_evidence_available_recheck","current_marker_difference_review":v.facts.Facts.RevisedEvidence++
    }
   }
  }
 }
 if len(used)!=len(targets)||historical!=c.Facts.Historical{return invalid}
 facts:=[]EndpointReportFacts{}
 for _,v:=range byDevice{if len(v.report.Actions)!=v.facts.Facts.Pending{return invalid};facts=append(facts,v.facts)}
 summaries,ok:=BuildEndpointDiagnosticSummaries(c.Facts,facts,now);if !ok{return invalid}
 out:=invalid;out.Status="review_available";out.Conclusion=c
 if len(summaries)==0{out.Status="no_followup_requests"}
 for _,s:=range summaries{v:=byDevice[s.Device];v.report.EndpointDiagnosticSummary=s;out.Endpoints=append(out.Endpoints,v.report)}
 return out
}
