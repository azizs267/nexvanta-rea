package restartknowledge

// ConclusionFacts keeps independent diagnostic partitions separate. Counts
// describe bounded workspace projections, not unique failures or repairs.
type ConclusionFacts struct {
 Requests int `json:"requests"`
 Requirements int `json:"requirements"`
 Supported int `json:"supported_requirements"`
 Pending int `json:"pending_requirements"`
 Findings int `json:"reported_findings"`
 Historical int `json:"historical_findings"`
 Targeted int `json:"targeted_reviews"`
 NoTargeted int `json:"no_targeted_review"`
 Omitted int `json:"omitted_review_targets"`
 ResolutionCurrent int `json:"current_reinvestigations"`
 ResolutionComplete int `json:"reported_reinvestigation_completions"`
 RevisedEvidence int `json:"revised_findings_with_bounded_evidence"`
 LaterCode int `json:"later_selected_code_observed"`
 LivePersistent int `json:"live_persistent_signal"`
 RetainedPersistent int `json:"retained_persistent_signal"`
 MaintenanceGap int `json:"maintenance_context_gap"`
 SignatureGap int `json:"signature_evidence_gap"`
 ObservationPending int `json:"observation_pending"`
 NoAction int `json:"no_reported_post_request_action"`
 Quiet int `json:"no_signal_unverified"`
 CodeAbsent int `json:"selected_code_absence_unverified"`
}

type DiagnosticConclusion struct {
 Status string `json:"status"`
 Facts ConclusionFacts `json:"facts"`
 ReviewReasons []string `json:"review_reasons"`
 Summary string `json:"summary"`
 Limitation string `json:"limitation"`
}

// ConcludeDiagnosticReview is deterministic and intentionally never certifies
// a diagnosis or recovery. Completion reports do not subtract conflicts.
func ConcludeDiagnosticReview(f ConclusionFacts) DiagnosticConclusion {
 invalid:=DiagnosticConclusion{Status:"invalid_context",ReviewReasons:[]string{},Summary:"Review inconsistent diagnostic projections before interpreting conclusions.",Limitation:"Bounded diagnostic review only. No verified cause, inspection, repair or recovery. Counts in different evidence partitions can overlap. Reported completion never clears a conflict or evidence requirement."}
 if f.Requests<0||f.Requests>64||f.Requirements<0||f.Requirements>704||f.Supported<0||f.Pending<0||f.Supported>f.Requirements||f.Pending!=f.Requirements-f.Supported||f.Findings<0||f.Findings>192||f.Historical<0||f.Historical>f.Findings||f.Targeted<0||f.Targeted>f.Findings-f.Historical||f.NoTargeted!=f.Findings-f.Historical-f.Targeted||f.Omitted<0||f.Omitted>f.Targeted||f.ResolutionCurrent<0||f.ResolutionCurrent>f.Targeted-f.Omitted||f.ResolutionComplete<0||f.ResolutionComplete>f.ResolutionCurrent||f.RevisedEvidence<0||f.RevisedEvidence>f.ResolutionCurrent{return invalid}
 for _,n:=range []int{f.LaterCode,f.LivePersistent,f.RetainedPersistent,f.MaintenanceGap,f.SignatureGap,f.ObservationPending,f.NoAction,f.Quiet,f.CodeAbsent}{if n<0||n>f.Requests{return invalid}}
 if f.LivePersistent+f.RetainedPersistent+f.MaintenanceGap+f.ObservationPending+f.NoAction+f.Quiet!=f.Requests||f.LaterCode+f.CodeAbsent+f.SignatureGap>f.Requests{return invalid}
 if f.Requests==0&&(f.Requirements!=0||f.Findings!=0){return invalid}
 out:=invalid;out.Facts=f;out.Status="no_followup_requests";out.Summary="No retained follow-up request is available for this diagnostic review."
 if f.Requests==0{return out}
 add:=func(n int,reason string){if n>0{out.ReviewReasons=append(out.ReviewReasons,reason)}}
 add(f.LaterCode,"later_selected_code_observed")
 add(f.LivePersistent,"live_signal_persists")
 add(f.RetainedPersistent,"review_historical_persistence")
 add(f.Targeted,"targeted_reinvestigation_required")
 add(f.Pending,"pending_evidence_requirements")
 add(f.MaintenanceGap,"maintenance_context_gap")
 add(f.SignatureGap,"signature_evidence_gap")
 add(f.NoAction,"post_request_action_not_reported")
 add(f.ObservationPending,"observation_window_pending")
 add(f.Quiet,"quiet_rule_unverified")
 add(f.CodeAbsent,"selected_code_absence_unverified")
 switch {
 case f.LaterCode>0||f.LivePersistent>0:out.Status="later_or_persistent_observations";out.Summary="Later selected-code or live persistent observations require review; cause and repair remain unverified."
 case f.RetainedPersistent>0:out.Status="historical_persistence_review";out.Summary="Retained persistent outcomes require fresh context before being interpreted as current."
 case f.Targeted>0||f.Pending>0||f.MaintenanceGap>0||f.SignatureGap>0:out.Status="diagnostic_review_required";out.Summary="Outstanding evidence gaps or targeted reviews prevent a stronger diagnostic conclusion."
 case f.NoAction>0||f.ObservationPending>0:out.Status="followup_observation_pending";out.Summary="A reported post-request action or its observation window remains pending."
 default:out.Status="bounded_observations_only";out.Summary="Available bounded observations can guide review; no verified recovery or root cause is established."
 }
 return out
}
