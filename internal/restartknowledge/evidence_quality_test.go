package restartknowledge

import (
 "testing"
 "time"
)

func TestClassifyEvidence(t *testing.T){
 n:=time.Date(2026,12,12,0,0,0,0,time.UTC);end:=n.Add(time.Minute)
 boot:=PlanEvidenceRef{Section:"boot_observation",BootRecord:1,At:&n}
 marker:=PlanEvidenceRef{Section:"system_marker",Record:2}
 timed:=marker;timed.At=&n
 action:=PlanEvidenceRef{Section:"maintenance_action",Revision:3,At:&n}
 cpu:=PlanEvidenceRef{Section:"cpu_run",BootRecord:1,At:&n,Until:&end};cpu2:=cpu;cpu2.BootRecord=2
 ram:=cpu2;ram.Section="ram_run"
 app:=PlanEvidenceRef{Section:"application_marker",BootRecord:1,Record:1,At:&n};app2:=app;app2.BootRecord=2;app2.Record=2
 reused:=app2;reused.Record=1
 for _,tc:=range []struct{name,kind string;refs []PlanEvidenceRef;want string;missing int}{
  {"missing marker time","inspect_crash_evidence",[]PlanEvidenceRef{boot,marker},"partially_timed_references",1},
  {"timed markers","inspect_crash_evidence",[]PlanEvidenceRef{boot,timed},"reference_set_present",0},
  {"missing anchor","inspect_crash_evidence",[]PlanEvidenceRef{timed},"incomplete_reference_set",0},
  {"history","compare_failure_evidence",[]PlanEvidenceRef{action,boot,marker},"partially_timed_references",1},
  {"missing action","compare_failure_evidence",[]PlanEvidenceRef{boot,timed},"incomplete_reference_set",0},
  {"resource","compare_resource_context",[]PlanEvidenceRef{cpu,cpu2},"reference_set_present",0},
  {"mixed metrics","compare_resource_context",[]PlanEvidenceRef{cpu,ram},"incomplete_reference_set",0},
  {"application","compare_application_context",[]PlanEvidenceRef{app,app2},"reference_set_present",0},
  {"reused application","compare_application_context",[]PlanEvidenceRef{app,reused},"incomplete_reference_set",0},
  {"conflict","resolve_association",[]PlanEvidenceRef{marker},"unresolved_identity",1},
  {"identity","resolve_record_identity",[]PlanEvidenceRef{action},"unresolved_identity",0},
  {"coverage","obtain_missing_evidence",[]PlanEvidenceRef{{Section:"coverage"}},"coverage_gap",0},
  {"empty","inspect_crash_evidence",nil,"unavailable",0},
  {"invalid","inspect_crash_evidence",[]PlanEvidenceRef{{Section:"invalid"}},"unavailable",0},
 }{t.Run(tc.name,func(t *testing.T){v:=ClassifyEvidence(BoundPlanEvidence(tc.kind,tc.refs));if v.Class!=tc.want||v.MissingMarkerTimes!=tc.missing||v.Reason==""{t.Fatal(v)}})}
}

func TestClassifyEvidenceLimits(t *testing.T){
 refs:=[]PlanEvidenceRef{};for i:=1;i<=20;i++{refs=append(refs,PlanEvidenceRef{Section:"system_marker",Record:uint64(i)})}
 g:=BoundPlanEvidence("inspect_crash_evidence",refs)
 if v:=ClassifyEvidence(g);v.Class!="display_limited"{t.Fatal(v)}
 g.Truncated=false;if v:=ClassifyEvidence(g);v.Class!="unavailable"{t.Fatal(v)}
}
