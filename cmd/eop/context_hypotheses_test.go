package main

import (
 "testing"
 "eop.local/s1lab/internal/restartknowledge"
)

func TestContextHypothesesAdapter(t *testing.T){
 u:=UnifiedDiagnosticReport{Status:"review_findings",RestartInvestigation:&RestartInvestigationReport{Status:"candidate_review",SourceClass:"native",Boots:[]RestartBootDossier{
  {Classification:"bugcheck_associated",BootRecords:[]uint64{1},SignatureStatus:"single_reported_code",Signatures:[]RestartSignatureReview{{Code:159,RecordIDs:[]uint64{11}}}},
  {Classification:"bugcheck_associated",BootRecords:[]uint64{2},SignatureStatus:"single_reported_code",Signatures:[]RestartSignatureReview{{Code:159,RecordIDs:[]uint64{12}}}},
 }},TemporalEvidence:&UnifiedTemporalReport{SourceClass:"synthetic",TemporalTimeline:restartknowledge.TemporalTimeline{Status:"review_available",ResourceEligible:true,RecurringContext:&restartknowledge.RecurringContext{Status:"repeated_context_observed",IndependentWindows:2,Patterns:[]restartknowledge.PatternEvidence{{Kind:"prior_sustained_cpu",Reviewable:2,Observed:2,BootRecords:[]uint64{1,2},Status:"repeated_context_observed"}}}}}}
 r:=makeContextHypotheses(u);if r==nil||r.Total!=1||r.Items[0].Kind!="recurring_numeric_signature"{t.Fatal(r)}
 u.TemporalEvidence.SourceClass="native"
 r=makeContextHypotheses(u);if r.Total!=2||r.Items[1].Kind!="prior_sustained_cpu"{t.Fatal(r)}
 u.RestartInvestigation.UnassignedRecords=[]uint64{99}
 r=makeContextHypotheses(u);if r.Status!="association_or_coverage_unavailable"||r.Total!=0{t.Fatal(r)}
 u.Status="device_disabled";if makeContextHypotheses(u)!=nil{t.Fatal("disabled device")}
}
