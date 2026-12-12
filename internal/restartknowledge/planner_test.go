package restartknowledge

import (
 "strings"
 "testing"
)

func TestInvestigationPlan(t *testing.T){
 kinds:=[]string{"prior_sustained_ram","prior_sustained_cpu","prior_application_marker","compare_failure_evidence","compare_repeated_signature","inspect_stop_code","inspect_unclean_shutdown","verify_restart_intent","obtain_stop_code","prior_sustained_cpu"}
 r:=PlanInvestigation(PlanInput{Eligible:true,Kinds:kinds})
 want:=[]string{"obtain_missing_evidence","inspect_crash_evidence","compare_failure_evidence","inspect_unclean_shutdown","compare_resource_context","compare_application_context","verify_restart_intent"}
 if r.Status!="review_available"||r.Total!=len(want)||len(r.Checks)!=len(want)||r.Truncated{t.Fatal(r)}
 for i,k:=range want{if r.Checks[i].Kind!=k||r.Checks[i].Fact==""||r.Checks[i].Check==""{t.Fatal(r)}}
 if kinds[0]!="prior_sustained_ram"{t.Fatal("mutated input")}
 for _,tc:=range []struct{name string;input PlanInput;status string;count int}{
  {"unavailable",PlanInput{},"evidence_unavailable",0},
  {"unresolved",PlanInput{Eligible:true,Unresolved:true,Kinds:kinds},"association_unresolved",1},
  {"invalid",PlanInput{Eligible:true,Kinds:[]string{"private raw text"}},"invalid_input",0},
  {"oversized",PlanInput{Eligible:true,Kinds:make([]string,65)},"invalid_input",0},
  {"empty",PlanInput{Eligible:true},"no_additional_checks",0},
  {"partial",PlanInput{Eligible:true,Partial:true},"review_available",1},
  {"identity overlap",PlanInput{Eligible:true,Kinds:[]string{"resolve_record_identity","compare_failure_evidence","prior_sustained_cpu"}},"review_available",2},
  {"dedup",PlanInput{Eligible:true,Kinds:[]string{"inspect_stop_code","compare_repeated_signature","inspect_stop_code"}},"review_available",1},
 }{t.Run(tc.name,func(t *testing.T){v:=PlanInvestigation(tc.input);if v.Status!=tc.status||v.Total!=tc.count||len(v.Checks)!=tc.count||v.Checks==nil{t.Fatal(v)};for _,c:=range v.Checks{if strings.Contains(c.Fact+c.Check,"private raw text")||tc.name=="identity overlap"&&c.Kind=="compare_failure_evidence"{t.Fatal(c)}};if tc.name=="unresolved"&&v.Checks[0].Kind!="resolve_association"{t.Fatal(v)}})}
}
