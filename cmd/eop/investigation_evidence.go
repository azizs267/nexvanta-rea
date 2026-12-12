package main

import (
 "time"
 "eop.local/s1lab/internal/restartknowledge"
)

// Evidence references remain on the authorized diagnostic report, not in
// AssistantCheck or the governed provider request. Sections refer to the
// same report; an absent timestamp is not an inferred failure time.
func investigationEvidence(r *RestartInvestigationReport,t *UnifiedTemporalReport,p restartknowledge.InvestigationPlan)[]restartknowledge.PlanEvidenceGroup{
 out:=[]restartknowledge.PlanEvidenceGroup{}
 if r==nil||(r.SourceClass!="native"&&r.SourceClass!="synthetic"){return out}
 for _,check:=range p.Checks{
  refs:=[]restartknowledge.PlanEvidenceRef{}
  stamp:=func(at time.Time)*time.Time{v:=at.UTC();return &v}
  addBoot:=func(id uint64){
   for _,b:=range r.Boots{for _,v:=range b.BootRecords{if v==id{refs=append(refs,restartknowledge.PlanEvidenceRef{Section:"boot_observation",BootRecord:id,At:stamp(b.At)})}}}
  }
  addMarker:=func(id uint64){refs=append(refs,restartknowledge.PlanEvidenceRef{Section:"system_marker",Record:id})}
  addTask:=func(c RestartReviewTask){for _,id:=range c.BootRecords{addBoot(id)};for _,id:=range c.EvidenceRecords{addMarker(id)}}
  if check.Kind=="resolve_association"{
   for _,id:=range r.UnassignedRecords{addMarker(id)}
   for _,b:=range r.Boots{
    if b.Classification=="ambiguous_boot_anchors"||b.Classification=="conflicting_restart_evidence"||b.SignatureStatus=="multiple_reported_codes_unresolved"{
     for _,id:=range b.BootRecords{addBoot(id)}
     for _,id:=range restartReviewRecords(b.UncleanRecords,b.BugcheckRecords,b.InitiatedRecords){addMarker(id)}
    }
   }
  }
  if check.Kind=="obtain_missing_evidence"{refs=append(refs,restartknowledge.PlanEvidenceRef{Section:"coverage"})}
  for _,c:=range r.ReviewQueue{
   match:=false
   switch check.Kind{
   case "resolve_association":match=c.Kind=="resolve_association"||c.Kind=="resolve_conflict"
   case "inspect_crash_evidence":match=c.Kind=="inspect_stop_code"||c.Kind=="compare_repeated_signature"
   case "obtain_missing_evidence":match=c.Kind=="obtain_stop_code"
   case "inspect_unclean_shutdown","verify_restart_intent":match=c.Kind==check.Kind
   }
   if match{addTask(c)}
  }
  if h:=r.MaintenanceContext;h!=nil&&h.SourceClass==r.SourceClass&&h.Status=="retained_rule_history"&&h.Recommendations.Status=="review_available"{
   for _,c:=range h.Recommendations.Checks{
    if c.Kind!=check.Kind{continue}
    for _,a:=range h.Attempts{if a.ActionRevision==c.ActionRevision{refs=append(refs,restartknowledge.PlanEvidenceRef{Section:"maintenance_action",Revision:a.ActionRevision,At:stamp(a.ActionAt)})}}
    if check.Kind=="compare_failure_evidence"{for _,s:=range c.Matches{addBoot(s.BootRecord);for _,id:=range s.EvidenceRecords{addMarker(id)}}}
   }
  }
  if t!=nil&&t.SourceClass==r.SourceClass&&t.Status=="review_available"&&t.RecurringContext!=nil&&t.RecurringContext.Status=="repeated_context_observed"{
   for _,pat:=range t.RecurringContext.Patterns{
    if pat.Status!="repeated_context_observed"||pat.Observed<2{continue}
    if !(check.Kind=="compare_resource_context"&&(pat.Kind=="prior_sustained_cpu"||pat.Kind=="prior_sustained_ram")||check.Kind=="compare_application_context"&&pat.Kind=="prior_application_marker"){continue}
    for _,b:=range t.Boots{
     if !restartIntersects(pat.BootRecords,[]uint64{b.Boot.Record}){continue}
     if pat.Kind=="prior_application_marker"&&t.ApplicationEligible&&!b.ApplicationTruncated{
      for _,a:=range b.Applications{if a.Relation=="before_boot_observation"&&a.At.Before(b.Boot.At)&&b.Boot.At.Sub(a.At)<=restartknowledge.TemporalWindow{refs=append(refs,restartknowledge.PlanEvidenceRef{Section:"application_marker",BootRecord:b.Boot.Record,Record:a.Record,At:stamp(a.At)})}}
     }else if t.ResourceEligible&&(pat.Kind=="prior_sustained_cpu"||pat.Kind=="prior_sustained_ram"){
      run,section:=b.PriorPressure.CPU.LatestQualifyingRun,"cpu_run"
      if pat.Kind=="prior_sustained_ram"{run,section=b.PriorPressure.RAM.LatestQualifyingRun,"ram_run"}
      if run!=nil&&run.End.Before(b.Boot.At)&&!run.Start.Before(b.Boot.At.Add(-restartknowledge.PriorPressureWindow)){refs=append(refs,restartknowledge.PlanEvidenceRef{Section:section,BootRecord:b.Boot.Record,At:stamp(run.Start),Until:stamp(run.End)})}
     }
    }
   }
  }
  group:=restartknowledge.BoundPlanEvidence(check.Kind,refs)
  quality:=restartknowledge.ClassifyEvidence(group)
  group.Quality=&quality
  out=append(out,group)
 }
 return out
}
