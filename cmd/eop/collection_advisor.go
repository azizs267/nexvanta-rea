package main

import "eop.local/s1lab/internal/restartknowledge"

// Project report gaps into fixed collection requests. Source mismatch never
// contributes supporting records. The report is read-only, with no new role.
func makeCollectionAdvisor(r *RestartInvestigationReport,t *UnifiedTemporalReport,p *UnifiedInvestigationPlan) restartknowledge.CollectionAdvisor {
 if r==nil||(r.SourceClass!="native"&&r.SourceClass!="synthetic"){return restartknowledge.AdviseCollection([]string{"refresh_system"})}
 if r.Status=="association_incomplete"||len(r.UnassignedRecords)>0||p.Status=="association_unresolved"{return restartknowledge.AdviseCollection([]string{"resolve_boot_identity"})}
 if r.Status!="candidate_review"&&r.Status!="repeated_unexpected_candidates"{return restartknowledge.AdviseCollection([]string{"refresh_system"})}
 gaps:=map[string]bool{}
 add:=func(k string){gaps[k]=true}
 if r.ReviewQueueTruncated||p.Truncated{add("review_report_limits")}
 if p.Status=="invalid_input"{add("reference_gap")}
 for _,b:=range r.Boots{
  if b.Classification=="ambiguous_boot_anchors"||b.Classification=="conflicting_restart_evidence"||b.SignatureStatus=="multiple_reported_codes_unresolved"{return restartknowledge.AdviseCollection([]string{"resolve_boot_identity"})}
  if b.Classification=="bugcheck_associated"{add("crash_metadata")}
  if b.Classification=="unclean_associated"{add("power_thermal")}
  if b.Classification=="restart_intent_observed"{add("restart_intent")}
 }
 for _,c:=range p.Checks{
  switch c.Kind{
  case "resolve_record_identity":add("resolve_history_identity")
  case "inspect_crash_evidence":add("crash_metadata")
  case "inspect_unclean_shutdown":add("power_thermal")
  case "verify_restart_intent":add("restart_intent")
  case "compare_failure_evidence":add("crash_metadata")
  case "obtain_missing_evidence":add("reference_gap")
  }
 }
 if h:=r.MaintenanceContext;h!=nil&&h.SourceClass==r.SourceClass{
  if h.Status=="history_invalid"{add("reference_gap")}
  if h.Status=="retained_rule_history"{
   if h.Recommendations.Truncated{add("review_report_limits")}
   if h.Recommendations.Status=="invalid_input"{add("reference_gap")}
   if h.Recommendations.Status=="review_available"{for _,c:=range h.Recommendations.Checks{if c.Kind=="obtain_missing_evidence"{add("maintenance_baseline")};if c.Kind=="resolve_record_identity"{add("resolve_history_identity")}}}
  }
 }
 if t==nil||t.SourceClass!=r.SourceClass||t.Status=="invalid_evidence"||t.Status=="system_evidence_unavailable"{
  add("resource_coverage");add("application_coverage")
 }else if t.Status=="association_unresolved"{return restartknowledge.AdviseCollection([]string{"resolve_boot_identity"})
 }else if t.Status=="review_available"{
  if !t.ResourceEligible{add("resource_coverage")}
  if !t.ApplicationEligible{add("application_coverage")}
  if t.Truncated{add("review_report_limits")}
  for _,b:=range t.Boots{
   if b.PriorPressure.Status!="prior_samples_observed"||b.PriorPressure.Gaps>0{add("resource_coverage")}
   if b.ApplicationTruncated{add("application_coverage");add("review_report_limits")}
  }
 }
 for _,g:=range p.Evidence{
  quality:=restartknowledge.ClassifyEvidence(g)
  if quality.MissingMarkerTimes>0{add("system_marker_time")}
  if g.Truncated{add("review_report_limits")}
  switch quality.Class{case "unavailable","incomplete_reference_set":add("reference_gap")}
 }
 kinds:=make([]string,0,len(gaps))
 for k:=range gaps{kinds=append(kinds,k)}
 return restartknowledge.AdviseCollection(kinds)
}
