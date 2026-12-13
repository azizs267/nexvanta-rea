package main

import (
 "sort"
 "time"
)

// RestartInvestigationReport is an additive read-only dossier; it never
// changes warning thresholds, lifecycle, security state or root-cause claims.
type RestartInvestigationReport struct {
 Status string `json:"status"`
 SourceClass string `json:"source_class"`
 RootCause string `json:"root_cause"`
 Unexpected24h int `json:"unexpected_candidates_24h"`
 UnassignedRecords []uint64 `json:"unassigned_records"`
 Boots []RestartBootDossier `json:"boots"`
 SignatureKnowledgeVersion string `json:"signature_knowledge_version"`
 RepeatedSignatures []RestartSignaturePattern `json:"repeated_signatures"`
 MaintenanceContext *RestartMaintenanceContext `json:"maintenance_context,omitempty"`
 ReviewQueue []RestartReviewTask `json:"review_queue"`
 ReviewQueueTotal int `json:"review_queue_total"`
 ReviewQueueTruncated bool `json:"review_queue_truncated"`
 Limitation string `json:"limitation"`
}
type RestartBootDossier struct{
 At time.Time `json:"boot_observed_at"`
 Classification string `json:"classification"`
 BootRecords []uint64 `json:"boot_records"`
 UncleanRecords []uint64 `json:"unclean_records"`
 BugcheckRecords []uint64 `json:"bugcheck_records"`
 InitiatedRecords []uint64 `json:"initiated_records"`
 BugcheckCodes []uint32 `json:"reported_bugcheck_codes"`
 FailureMode string `json:"failure_mode_review"`
 SignatureStatus string `json:"signature_status"`
 Signatures []RestartSignatureReview `json:"signatures"`
 UpdateContext *RestartUpdateContext `json:"update_context,omitempty"`
 Context []UnifiedDiagnosticFinding `json:"context"`
 MissingEvidence []string `json:"missing_evidence"`
 NextCheck string `json:"next_check"`
}
func restartIntersects(a,b []uint64)bool{
 for _,x:=range a{for _,y:=range b{if x==y{return true}}}
 return false
}
func makeRestartInvestigation(d Device,u UnifiedDiagnosticReport,now time.Time)*RestartInvestigationReport{
 if d.Disabled{return nil}
 r:=&RestartInvestigationReport{Status:"evidence_unavailable",SourceClass:"unknown",RootCause:"unknown",Boots:[]RestartBootDossier{},UnassignedRecords:[]uint64{},SignatureKnowledgeVersion:restartSignatureVersion,RepeatedSignatures:[]RestartSignaturePattern{},ReviewQueue:[]RestartReviewTask{},
  Limitation:"Bounded candidate associations, not confirmed reboot counts or root cause. Boot observation is not failure onset. Context is not causal evidence; no inference of security compromise, power failure or hardware fault. No automated remediation."}
 for _,c:=range u.Coverage{if c.Stream=="system"{r.SourceClass=c.Status;break}}
 if (r.SourceClass!="native"&&r.SourceClass!="synthetic")||d.Reliability==nil{return r}
 snapshot:=d.Reliability.Snapshot
 c:=correlateBoots(snapshot.Events,snapshot.CollectedAt,now,snapshot.Truncated)
 r.UnassignedRecords=append(r.UnassignedRecords,c.Unassigned...)
 if c.Status!="candidate_associations"{r.Status=c.Status;return r}
 r.Status="candidate_review"
 r.Unexpected24h=c.Unexpected24h
 if len(c.Unassigned)>0{r.Status="association_incomplete"}else if c.RepeatedPattern{r.Status="repeated_unexpected_candidates"}
 for _,boot:=range c.Candidates{
  if boot.At.Before(snapshot.CollectedAt.Add(-24*time.Hour))||boot.At.After(snapshot.CollectedAt){continue}
  x:=RestartBootDossier{At:boot.At,Classification:boot.Classification,BootRecords:boot.BootRecords,UncleanRecords:boot.UncleanRecords,BugcheckRecords:boot.BugcheckRecords,InitiatedRecords:boot.InitiatedRecords,
   BugcheckCodes:[]uint32{},Context:[]UnifiedDiagnosticFinding{},MissingEvidence:[]string{"Independent boot identity and failure onset"},
   FailureMode:"No uniquely supported failure mode.",NextCheck:"Review boot boundaries and authorized system logs."}
  switch boot.Classification{
  case "bugcheck_associated":
   x.FailureMode="OS bugcheck marker associated with this boot candidate; failing component unknown."
   x.MissingEvidence=append(x.MissingEvidence,"Authorized crash dump metadata and stack evidence","Driver and hardware failure timeline")
   x.NextCheck="Compare reported bugcheck codes with authorized dump analysis; verify driver and hardware evidence."
  case "unclean_associated":
   x.FailureMode="Unclean shutdown marker associated; power loss, forced reset and crash remain alternatives."
   x.MissingEvidence=append(x.MissingEvidence,"Independent power, UPS and thermal logs","Authorized crash evidence")
   x.NextCheck="Check power and thermal evidence and whether a crash dump was created."
  case "restart_intent_observed":
   x.FailureMode="Restart intent observed; successful planned restart not established."
   x.MissingEvidence=append(x.MissingEvidence,"Approved maintenance and restart completion record")
   x.NextCheck="Compare restart intent with authorized maintenance records."
  case "conflicting_restart_evidence","ambiguous_boot_anchors":
   x.FailureMode="Conflicting or ambiguous evidence; do not classify this as an unexpected restart."
   x.NextCheck="Resolve conflicting markers and boot identity before drawing conclusions."
  }
  // Only unambiguous candidate associations get boot-specific context.
  if boot.Classification=="bugcheck_associated"||boot.Classification=="unclean_associated"{
   codes:=map[uint32]bool{}
   for _,e:=range snapshot.Events{
    if e.Bugcheck!=nil&&*e.Bugcheck!=0&&restartIntersects([]uint64{e.RecordID},boot.BugcheckRecords){codes[*e.Bugcheck]=true}
   }
   for v:=range codes{x.BugcheckCodes=append(x.BugcheckCodes,v)}
   sort.Slice(x.BugcheckCodes,func(i,j int)bool{return x.BugcheckCodes[i]<x.BugcheckCodes[j]})
   for _,f:=range u.Findings{
    if f.SourceClass!=r.SourceClass{continue}
    // Only direct boot anchor matching for resource observations; never
    // attach global driver/software differences or unrelated application events.
    if f.Code=="resource_pressure_before_boot_observation"&&restartIntersects(f.SystemRecords,boot.BootRecords){
     x.Context=append(x.Context,f)
    }
   }
  }
  x.SignatureStatus,x.Signatures=reviewRestartSignatures(x,snapshot.Events)
 r.Boots=append(r.Boots,x)
 }
 enrichRestartPatterns(r,d.Reliability,now)
 r.ReviewQueue=collectRestartReviewTasks(r)
 r.ReviewQueueTotal=len(r.ReviewQueue)
 r.ReviewQueueTruncated=r.ReviewQueueTotal>restartReviewLimit
 if r.ReviewQueueTruncated{r.ReviewQueue=r.ReviewQueue[:restartReviewLimit]}
 return r
}

 // RestartReviewTask is an evidence collection request, not a remediation or causal ranking.
 type RestartReviewTask struct {
  Kind string `json:"kind"`
  BootRecords []uint64 `json:"boot_records"`
  EvidenceRecords []uint64 `json:"evidence_records"`
  Check string `json:"check"`
 }

 const restartReviewLimit = 32

 // Return a deterministic, distinct evidence list without modifying the dossier.
 func restartReviewRecords(groups ...[]uint64) []uint64 {
  out:=[]uint64{}
  seen:=map[uint64]bool{}
  for _,group:=range groups{
   for _,id:=range group{
    if id!=0&&!seen[id]{out=append(out,id);seen[id]=true}
   }
  }
  sort.Slice(out,func(i,j int)bool{return out[i]<out[j]})
  return out
 }

 func buildRestartReviewQueue(r *RestartInvestigationReport) []RestartReviewTask {
  out:=collectRestartReviewTasks(r)
  if len(out)>restartReviewLimit{return out[:restartReviewLimit]}
  return out
 }

 func collectRestartReviewTasks(r *RestartInvestigationReport) []RestartReviewTask {
  out:=[]RestartReviewTask{}
  if r==nil{return out}
  if len(r.UnassignedRecords)>0{
   return append(out,RestartReviewTask{"resolve_association",[]uint64{},restartReviewRecords(r.UnassignedRecords),"Resolve unassigned markers and boot boundaries before prioritizing failure evidence."})
  }
  for _,b:=range r.Boots{
   if b.Classification=="conflicting_restart_evidence"||b.Classification=="ambiguous_boot_anchors"||b.SignatureStatus=="multiple_reported_codes_unresolved"{
    out=append(out,RestartReviewTask{"resolve_conflict",restartReviewRecords(b.BootRecords),restartReviewRecords(b.UncleanRecords,b.BugcheckRecords,b.InitiatedRecords),"Reconcile original event records and boot identity before interpreting failure markers."})
   }
  }
  for _,p:=range r.RepeatedSignatures{
   var evidence []uint64
   for _,b:=range r.Boots{
    if b.Classification=="bugcheck_associated"&&b.SignatureStatus=="single_reported_code"&&len(b.Signatures)==1&&b.Signatures[0].Code==p.Code&&restartIntersects(b.BootRecords,p.BootRecords){
     evidence=append(evidence,b.Signatures[0].RecordIDs...)
    }
   }
   out=append(out,RestartReviewTask{"compare_repeated_signature",restartReviewRecords(p.BootRecords),restartReviewRecords(evidence),p.NextCheck})
  }
  for _,b:=range r.Boots{
   anchors:=restartReviewRecords(b.BootRecords)
   switch {
   case b.Classification=="bugcheck_associated"&&b.SignatureStatus=="single_reported_code"&&len(b.Signatures)==1:
    out=append(out,RestartReviewTask{"inspect_stop_code",anchors,restartReviewRecords(b.Signatures[0].RecordIDs),b.Signatures[0].NextCheck})
   case b.Classification=="bugcheck_associated"&&b.SignatureStatus=="numeric_code_unavailable":
    out=append(out,RestartReviewTask{"obtain_stop_code",anchors,restartReviewRecords(b.BugcheckRecords),b.NextCheck})
   case b.Classification=="unclean_associated":
    out=append(out,RestartReviewTask{"inspect_unclean_shutdown",anchors,restartReviewRecords(b.UncleanRecords),b.NextCheck})
   case b.Classification=="restart_intent_observed":
    out=append(out,RestartReviewTask{"verify_restart_intent",anchors,restartReviewRecords(b.InitiatedRecords),b.NextCheck})
   }
  }
  return out
 }
