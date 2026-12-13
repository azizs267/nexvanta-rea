package main

import (
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

// Only a validated post-request action can be compared. The current dossier
// is bounded to 24 hours; a negative observation is never a recovery claim.
func workspaceSignatureReview(s State,w restartknowledge.ClusterWorkspace,row restartknowledge.FollowupRow,now time.Time)*restartknowledge.FollowupSignatureReview{
 a:=row.ActionReview
 if row.Status!="task_available"||a.ActionAt==nil||a.ActionRevision<1{return nil}
 d,ok:=s.Devices[row.Device]
 if !ok||d.Disabled||d.ID!=row.Device{return nil}
 var base []restartknowledge.Signature
 for _,t:=range d.MaintenanceTasks{
  if t.ID!=row.TaskID||t.Opening.Rule!="EW-RESTART"||t.Opening.SourceClass!=w.Source||a.ActionRevision>len(t.History){continue}
  e:=t.History[a.ActionRevision-1]
  if e.Action!="record_action"||e.Revision!=a.ActionRevision||!e.At.Equal(*a.ActionAt){continue}
  if e.RestartBaseline!=nil&&validRestartActionBaseline(e.RestartBaseline,t.Opening.Rule,w.Source,e.Action,e.At){base=e.RestartBaseline.Signatures}
 }
 cutoff:=*a.ActionAt
 if a.ReviewedAt!=nil{cutoff=*a.ReviewedAt}
 var current []restartknowledge.Signature
 eligible:=false
 if p:=d.Reliability;p!=nil&&p.Snapshot.CollectedAt.After(cutoff)&&p.ReceivedAt.After(cutoff)&&managementDeviceCoverage(d,now)[1]==w.Source{
  report:=makeRestartInvestigation(d,UnifiedDiagnosticReport{Coverage:[]UnifiedDiagnosticCoverage{{Stream:"system",Status:w.Source}}},now)
  current,eligible=restartBaselineRows(report,cutoff,p.Snapshot.CollectedAt)
 }
 out:=restartknowledge.CompareFollowupSignature(w.Code,base,current,eligible)
 return &out
}
