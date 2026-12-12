package main

import "eop.local/s1lab/internal/restartknowledge"

type UnifiedInvestigationPlan struct {
 SourceClass string `json:"source_class"`
 restartknowledge.InvestigationPlan
 Evidence []restartknowledge.PlanEvidenceGroup `json:"evidence"`
 CollectionAdvisor restartknowledge.CollectionAdvisor `json:"collection_advisor"`
}

// Only project fixed kinds from the same-source diagnostic report. The
// detailed evidence remains available in the original authorized dossier.
func makeInvestigationPlan(r *RestartInvestigationReport,t *UnifiedTemporalReport)*UnifiedInvestigationPlan{
 if r==nil{return nil}
 input:=restartknowledge.PlanInput{Kinds:[]string{}}
 out:=&UnifiedInvestigationPlan{SourceClass:r.SourceClass}
 if r.SourceClass=="native"||r.SourceClass=="synthetic"{
  input.Eligible=r.Status=="candidate_review"||r.Status=="repeated_unexpected_candidates"||r.Status=="association_incomplete"
  input.Unresolved=len(r.UnassignedRecords)>0||r.Status=="association_incomplete"
  for _,b:=range r.Boots{
   if b.Classification=="ambiguous_boot_anchors"||b.Classification=="conflicting_restart_evidence"||b.SignatureStatus=="multiple_reported_codes_unresolved"{input.Unresolved=true}
  }
  input.Partial=r.ReviewQueueTruncated
  for _,c:=range r.ReviewQueue{
   if c.Kind=="resolve_association"||c.Kind=="resolve_conflict"{input.Unresolved=true;continue}
   input.Kinds=append(input.Kinds,c.Kind)
  }
  if h:=r.MaintenanceContext;h!=nil{
   if h.SourceClass!=r.SourceClass||h.Status=="history_invalid"{input.Partial=true}else if h.Status=="retained_rule_history"{
    if h.Recommendations.Truncated||h.Recommendations.Status=="invalid_input"{input.Partial=true}
    if h.Recommendations.Status=="review_available"{for _,c:=range h.Recommendations.Checks{input.Kinds=append(input.Kinds,c.Kind)}}
   }
  }
  if t==nil||t.SourceClass!=r.SourceClass||t.Status=="association_unresolved"||t.Status=="invalid_evidence"{
   input.Partial=true
  }else if t.Status=="review_available"{
   if !t.ResourceEligible||!t.ApplicationEligible||t.Truncated{input.Partial=true}
   for _,b:=range t.Boots{if b.PriorPressure.Status!="prior_samples_observed"||b.ApplicationTruncated{input.Partial=true}}
   if c:=t.RecurringContext;c!=nil{
    if c.Status=="boot_limit_exceeded"{input.Partial=true}
    if c.Status=="repeated_context_observed"{
     for _,p:=range c.Patterns{if p.Status=="repeated_context_observed"&&p.Observed>=2{input.Kinds=append(input.Kinds,p.Kind)}}
    }
   }
  }
 }
 out.InvestigationPlan=restartknowledge.PlanInvestigation(input)
 out.Evidence=investigationEvidence(r,t,out.InvestigationPlan)
 out.CollectionAdvisor=makeCollectionAdvisor(r,t,out)
 return out
}
