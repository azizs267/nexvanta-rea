package restartknowledge

import (
 "testing"
 "time"
)

func TestBoundPlanEvidence(t *testing.T){
 n:=time.Date(2026,12,12,0,0,0,0,time.UTC);end:=n.Add(time.Minute)
 refs:=[]PlanEvidenceRef{{Section:"system_marker",Record:5},{Section:"cpu_run",BootRecord:2,At:&n,Until:&end},{Section:"boot_observation",BootRecord:2,At:&n},{Section:"system_marker",Record:5}}
 r:=BoundPlanEvidence("compare_resource_context",refs)
 if r.Status!="references_available"||r.Total!=3||len(r.Refs)!=3||r.Refs[0].Section!="boot_observation"||r.Refs[2].At!=nil{t.Fatal(r)}
 *r.Refs[0].At=end;if !refs[2].At.Equal(n){t.Fatal("source mutated")}
 for _,tc:=range []struct{name string;refs []PlanEvidenceRef;status string}{
  {"empty",nil,"no_retained_reference"},
  {"missing time",[]PlanEvidenceRef{{Section:"boot_observation",BootRecord:1}},"invalid_evidence"},
  {"invalid section",[]PlanEvidenceRef{{Section:"raw_payload"}},"invalid_evidence"},
  {"invalid revision",[]PlanEvidenceRef{{Section:"maintenance_action",Revision:33,At:&n}},"invalid_evidence"},
  {"reversed run",[]PlanEvidenceRef{{Section:"ram_run",BootRecord:1,At:&end,Until:&n}},"invalid_evidence"},
  {"invalid app",[]PlanEvidenceRef{{Section:"application_marker",Record:5,At:&n}},"invalid_evidence"},
  {"coverage",[]PlanEvidenceRef{{Section:"coverage"}},"references_available"},
  {"overflow",make([]PlanEvidenceRef,4097),"invalid_evidence"},
 }{t.Run(tc.name,func(t *testing.T){v:=BoundPlanEvidence("obtain_missing_evidence",tc.refs);if v.Status!=tc.status||v.Refs==nil{t.Fatal(v)};if tc.status=="invalid_evidence"&&len(v.Refs)!=0{t.Fatal(v)}})}
 if v:=BoundPlanEvidence("untrusted",refs);v.Kind!=""||v.Status!="invalid_evidence"{t.Fatal(v)}
}

func TestPlanEvidenceLimit(t *testing.T){
 refs:=[]PlanEvidenceRef{};for i:=20;i>=1;i--{refs=append(refs,PlanEvidenceRef{Section:"system_marker",Record:uint64(i)})}
 r:=BoundPlanEvidence("resolve_association",refs)
 if !r.Truncated||r.Total!=20||len(r.Refs)!=16||r.Refs[0].Record!=1||r.Refs[15].Record!=16{t.Fatal(r)}
}
