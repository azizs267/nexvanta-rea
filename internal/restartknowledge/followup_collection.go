package restartknowledge

// AdviseFollowupCollection uses the current validated projection, rather than
// inferring an evidence gap from an old acknowledgement. No jobs are created.
func AdviseFollowupCollection(r FollowupRow, delta *EvidenceDelta) CollectionAdvisor {
 c:=OutcomeCounts{}
 if !countOutcome(&c,r)||!validEscalationCounts(c,1){return AdviseCollection([]string{"invalid"})}
 if delta!=nil&&TriageEvidenceDelta(*delta).Status=="invalid_delta"{return AdviseCollection([]string{"invalid"})}
 if r.Status=="device_unavailable"{
  out:=AdviseCollection(nil);out.Status="endpoint_unavailable";return out
 }
 kinds:=[]string{}
 if r.EvidenceGeneration==""{kinds=append(kinds,"refresh_system")}
 if r.Status=="history_invalid"{kinds=append(kinds,"resolve_history_identity")}
 switch r.ActionReview.Status{
 case "invalid_action_context":kinds=append(kinds,"reference_gap")
 case "evidence_unavailable","observation_pending":kinds=append(kinds,"maintenance_baseline","review_report_limits")
 case "persistent_signal_observed":kinds=append(kinds,"system_marker_time","maintenance_baseline")
 case "no_signal_unverified":kinds=append(kinds,"review_report_limits")
 }
 if s:=r.SignatureReview;s!=nil{
  switch s.Status{
  case "record_identity_overlap_unresolved":kinds=append(kinds,"resolve_boot_identity")
  case "baseline_unavailable","cluster_code_not_in_baseline":kinds=append(kinds,"maintenance_baseline")
  case "later_evidence_unavailable":kinds=append(kinds,"review_report_limits","maintenance_baseline")
  case "invalid_signature_context":kinds=append(kinds,"reference_gap")
  case "later_cluster_code_observed":kinds=append(kinds,"crash_metadata","system_marker_time")
  case "no_cluster_code_observed_unverified":kinds=append(kinds,"review_report_limits")
  }
 }else if r.ActionReview.ActionAt!=nil{kinds=append(kinds,"reference_gap")}
 if delta!=nil&&delta.Status=="other_projection_change"{kinds=append(kinds,"reference_gap")}
 return AdviseCollection(kinds)
}
