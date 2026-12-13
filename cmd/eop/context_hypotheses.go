package main

import "eop.local/s1lab/internal/restartknowledge"

// Reuse validated boot, temporal and maintenance projections. No new
// correlation across devices, sources or different numeric signatures.
func makeContextHypotheses(u UnifiedDiagnosticReport)*restartknowledge.ContextHypotheses{
 in,ok:=contextHypothesisInput(u);if !ok{return nil}
 out:=restartknowledge.ReviewContextHypotheses(in);return &out
}

func contextHypothesisInput(u UnifiedDiagnosticReport)(restartknowledge.HypothesisContextInput,bool){
 r:=u.RestartInvestigation
 if r==nil||u.Status=="device_disabled"||u.Status=="evidence_unavailable"{return restartknowledge.HypothesisContextInput{},false}
 in:=restartknowledge.HypothesisContextInput{Source:r.SourceClass,Resolved:(r.Status=="candidate_review"||r.Status=="repeated_unexpected_candidates")&&len(r.UnassignedRecords)==0}
 finish:=func()(restartknowledge.HypothesisContextInput,bool){return in,true}
 if !in.Resolved{return finish()}
 if r.SourceClass!="native"&&r.SourceClass!="synthetic"{return finish()}
 codes:=map[uint64]uint32{}
 for _,b:=range r.Boots{
  if b.Classification=="ambiguous_boot_anchors"||b.Classification=="conflicting_restart_evidence"||b.SignatureStatus=="multiple_reported_codes_unresolved"{in.Resolved=false;return finish()}
  if b.Classification!="bugcheck_associated"&&b.Classification!="unclean_associated"{continue}
  if len(b.BootRecords)!=1{in.Resolved=false;return finish()}
  id:=b.BootRecords[0]
  var code uint32
  if b.Classification=="bugcheck_associated"&&b.SignatureStatus=="single_reported_code"{
   if len(b.Signatures)!=1||b.Signatures[0].Code==0||len(b.Signatures[0].RecordIDs)==0{in.Resolved=false;return finish()}
   code=b.Signatures[0].Code
  }
  in.Boots=append(in.Boots,restartknowledge.HypothesisBoot{Record:id,Code:code});codes[id]=code
 }
 if t:=u.TemporalEvidence;t!=nil&&t.SourceClass==r.SourceClass&&t.Status=="review_available"&&!t.Truncated&&t.RecurringContext!=nil&&t.RecurringContext.Status=="repeated_context_observed"{
  for _,p:=range t.RecurringContext.Patterns{
   if p.Status!="repeated_context_observed"{continue}
   if p.Observed!=len(p.BootRecords)||p.Observed<2||p.Observed>p.Reviewable||p.Reviewable>t.RecurringContext.IndependentWindows{in.Resolved=false;return finish()}
   if (p.Kind=="prior_sustained_cpu"||p.Kind=="prior_sustained_ram")&&!t.ResourceEligible||p.Kind=="prior_application_marker"&&!t.ApplicationEligible{in.Resolved=false;return finish()}
   in.Patterns=append(in.Patterns,restartknowledge.HypothesisPattern{Kind:p.Kind,Records:p.BootRecords})
  }
 }
 if h:=r.MaintenanceContext;h!=nil&&h.SourceClass==r.SourceClass&&h.Status=="retained_rule_history"{
  for _,a:=range h.Attempts{
   if a.SignatureComparison!="later_same_numeric_code_observed"{continue}
   if a.Baseline==nil||a.Baseline.SourceClass!=r.SourceClass||!restartknowledge.Valid(a.Baseline.Signatures)||!restartknowledge.Valid(a.LaterSameCode){in.Resolved=false;return finish()}
   baseline:=map[uint32]bool{};for _,s:=range a.Baseline.Signatures{baseline[s.Code]=true}
   m:=restartknowledge.HypothesisMaintenance{Revision:a.ActionRevision}
   for _,s:=range a.LaterSameCode{
    if !baseline[s.Code]||codes[s.BootRecord]!=s.Code{in.Resolved=false;return finish()}
    m.Records=append(m.Records,s.BootRecord)
   }
   in.Maintenance=append(in.Maintenance,m)
  }
 }
 return finish()
}
