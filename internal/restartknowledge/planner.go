package restartknowledge

// PlanInput contains only fixed evidence categories from one source and
// endpoint. No raw event fields or arbitrary recommendation text is accepted.
type PlanInput struct {
 Eligible bool
 Unresolved bool
 Partial bool
 Kinds []string
}

type InvestigationPlan struct {
 Status string `json:"status"`
 Total int `json:"total"`
 Truncated bool `json:"truncated"`
 Checks []AssistantCheck `json:"checks"`
 Limitation string `json:"limitation"`
}

const InvestigationPlanLimit = 8

// PlanInvestigation orders evidence checks, never causes or actions. A global
// association conflict blocks all comparisons; historical identity overlap
// blocks the affected historical signature comparison, not current evidence.
func PlanInvestigation(in PlanInput) InvestigationPlan {
 out:=InvestigationPlan{Status:"evidence_unavailable",Checks:[]AssistantCheck{},Limitation:"Deterministic investigation order, not causal probability, verified repair or a failure prediction. Checks use retained evidence categories only; no execution."}
 add:=func(kind,fact,check string){out.Checks=append(out.Checks,AssistantCheck{kind,fact,check})}
 if !in.Eligible {return out}
 if in.Unresolved {
  add("resolve_association","Boot or stop-code association is unresolved.","Verify original System records and boot boundaries before comparing failure evidence.")
  out.Status="association_unresolved";out.Total=1;return out
 }
 out.Status="invalid_input"
 if len(in.Kinds)>64{return out}
 seen:=map[string]bool{}
 for _,k:=range in.Kinds{
  switch k{
  case "resolve_record_identity","compare_failure_evidence","compare_repeated_signature","inspect_stop_code","obtain_stop_code","inspect_unclean_shutdown","verify_restart_intent","obtain_missing_evidence","prior_sustained_cpu","prior_sustained_ram","prior_application_marker":seen[k]=true
  default:return out
  }
 }
 if seen["resolve_record_identity"]{add("resolve_record_identity","Historical record identity overlaps.","Resolve System log identity before using historical signature comparisons.")}
 if in.Partial||seen["obtain_missing_evidence"]||seen["obtain_stop_code"]{add("obtain_missing_evidence","Some relevant baseline, signature or observation coverage is missing or limited.","Collect eligible missing evidence and review omitted checks before interpreting outcomes.")}
 if seen["compare_repeated_signature"]||seen["inspect_stop_code"]{add("inspect_crash_evidence","Reported numeric stop-code evidence is available for review.","Compare authorized crash dump and driver evidence; numeric code equality is not a shared cause.")}
 if seen["compare_failure_evidence"]&&!seen["resolve_record_identity"]{add("compare_failure_evidence","A later numeric code matches a retained maintenance baseline.","Compare earlier and later crash evidence with reported maintenance; repair effectiveness is unverified.")}
 if seen["inspect_unclean_shutdown"]{add("inspect_unclean_shutdown","Unclean shutdown evidence is retained.","Review independent power, thermal and crash evidence without assuming the failure mode.")}
 if seen["prior_sustained_cpu"]||seen["prior_sustained_ram"]{add("compare_resource_context","Sustained high resource samples recur in non-overlapping boot observation windows.","Compare process-level resource samples and independent failure timelines; boot time is not failure onset.")}
 if seen["prior_application_marker"]{add("compare_application_context","Earlier application crash markers occur in multiple non-overlapping boot observation windows.","Compare application versions, event signatures and authorized crash evidence; shared cause is unknown.")}
 if seen["verify_restart_intent"]{add("verify_restart_intent","Restart intent evidence is retained.","Verify approved maintenance and restart completion records.")}
 out.Total=len(out.Checks)
 out.Status="review_available"
 if out.Total==0{out.Status="no_additional_checks"}
 if out.Total>InvestigationPlanLimit{out.Truncated=true;out.Checks=out.Checks[:InvestigationPlanLimit]}
 return out
}
