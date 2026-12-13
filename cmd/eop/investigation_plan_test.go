package main

import (
 "bytes"
 "strings"
 "testing"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestUnifiedInvestigationPlanner(t *testing.T){
 r:=&RestartInvestigationReport{SourceClass:"synthetic",Status:"candidate_review",ReviewQueue:[]RestartReviewTask{{Kind:"inspect_stop_code",Check:"private arbitrary text"}}}
 v:=&UnifiedTemporalReport{SourceClass:"synthetic",TemporalTimeline:restartknowledge.TemporalTimeline{Status:"review_available",ResourceEligible:true,ApplicationEligible:true,RecurringContext:&restartknowledge.RecurringContext{Status:"repeated_context_observed",Patterns:[]restartknowledge.PatternEvidence{{Kind:"prior_sustained_cpu",Status:"repeated_context_observed",Observed:2}}}}}
 plan:=makeInvestigationPlan(r,v)
 if plan==nil||plan.Status!="review_available"||len(plan.Checks)!=2||plan.Checks[0].Kind!="inspect_crash_evidence"||plan.Checks[1].Kind!="compare_resource_context"{t.Fatal(plan)}
 var b bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&b,UnifiedDiagnosticReport{InvestigationPlan:plan});e!=nil||!strings.Contains(b.String(),"Prioritized investigation plan")||strings.Contains(b.String(),"private arbitrary text"){t.Fatal(e,b.String())}
 v.SourceClass="native"
 plan=makeInvestigationPlan(r,v)
 if len(plan.Checks)!=2||plan.Checks[0].Kind!="obtain_missing_evidence"||plan.Checks[1].Kind!="inspect_crash_evidence"{t.Fatal(plan)}
 r.UnassignedRecords=[]uint64{4}
 plan=makeInvestigationPlan(r,v)
 if plan.Status!="association_unresolved"||len(plan.Checks)!=1||plan.Checks[0].Kind!="resolve_association"{t.Fatal(plan)}
 r.SourceClass="stale"
 plan=makeInvestigationPlan(r,v)
 if plan.Status!="evidence_unavailable"||len(plan.Checks)!=0{t.Fatal(plan)}
 if assistantIntent("Restart investigation plan?")!="restart_plan"{t.Fatal("planner intent unavailable")}
}
