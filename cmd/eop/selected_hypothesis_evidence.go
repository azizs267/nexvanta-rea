package main

import (
 "time"
 "eop.local/s1lab/internal/restartknowledge"
)

// Current snapshot context is separate from post-request collection receipts.
// Only the exact requested device and workspace source/code are reviewed.
func makeSelectedHypothesisEvidence(s State,id,source string,code uint32,now time.Time) restartknowledge.SelectedHypothesisEvidence {
 empty:=func(status string)restartknowledge.SelectedHypothesisEvidence{return restartknowledge.EmptySelectedHypothesisEvidence(source,code,status)}
 if code==0||(source!="native"&&source!="synthetic"){return empty("invalid_context")}
 d,ok:=s.Devices[id]
 if !ok||d.ID!=id||d.Disabled||!uuidRE.MatchString(id){return empty("endpoint_unavailable")}
 q:=managementDeviceCoverage(d,now)
 if q[1]!=source||d.Reliability==nil{return empty("eligible_same_source_snapshot_unavailable")}
 u:=UnifiedDiagnosticReport{Status:"review_findings",Coverage:[]UnifiedDiagnosticCoverage{{Stream:"system",Status:source}}}
 r:=makeRestartInvestigation(d,u,now)
 if r==nil||r.SourceClass!=source{return empty("invalid_context")}
 u.RestartInvestigation=r
 r.MaintenanceContext=makeRestartMaintenanceContext(d,r,now)
 u.TemporalEvidence=makeTemporalEvidence(d,r,q)
 in,ok:=contextHypothesisInput(u)
 if !ok{return empty("invalid_context")}
 snap:=d.Reliability
 if !in.Resolved{return empty("association_or_coverage_unavailable")}
 collected:=snap.Snapshot.CollectedAt
 // Validate identities for the complete numeric dossier, not just the selected code.
 _,ok=restartBaselineRows(r,collected.Add(-24*time.Hour-time.Nanosecond),collected)
 if !ok{return empty("association_or_coverage_unavailable")}
 boots:=[]restartknowledge.SelectedBootEvidence{}
 for _,b:=range r.Boots{
  if b.Classification!="bugcheck_associated"||b.SignatureStatus!="single_reported_code"||len(b.Signatures)!=1||b.Signatures[0].Code!=code{continue}
  if len(b.BootRecords)!=1{return empty("invalid_context")}
  v:=restartknowledge.SelectedBootEvidence{BootRecord:b.BootRecords[0],At:b.At,Markers:b.Signatures[0].RecordIDs}
  if x:=b.UpdateContext;x!=nil{v.Update=&restartknowledge.SelectedUpdateEvidence{At:x.At,Records:x.RecordIDs,EarlierBoots:x.EarlierSameCodeBootRecords}}
  boots=append(boots,v)
 }
 return restartknowledge.ReviewSelectedHypothesisEvidence(in,code,boots,collected,snap.ReceivedAt,now)
}
