package main

import (
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

// Both GET and successful mutation responses use the same read-only receipt
// projection. The operator lifecycle is never advanced by snapshot arrival.
func makeCollectionTrackingReport(s State,w restartknowledge.ClusterWorkspace,f restartknowledge.FollowupReport,now time.Time) restartknowledge.CollectionTracking {
 out:=restartknowledge.ReviewCollectionTracking(w,f,now)
 for i:=range out.Items{
  item:=&out.Items[i]
  d,ok:=s.Devices[item.Device]
  available:=ok&&!d.Disabled&&d.ID==item.Device&&uuidRE.MatchString(item.Device)
  var receipt *restartknowledge.SystemReceipt
  if available&&item.CurrentRequest&&d.Reliability!=nil&&managementDeviceCoverage(d,now)[1]==w.Source{
   receipt=&restartknowledge.SystemReceipt{Device:d.ID,Source:w.Source,CollectedAt:d.Reliability.Snapshot.CollectedAt,ReceivedAt:d.Reliability.ReceivedAt}
  }
  review:=restartknowledge.CorrelateCollectionReceipt(w.Source,*item,available,receipt,now)
  item.ReceiptReview=&review
  validation:=reviewCollectionEvidence(d,w,*item,review,now)
  item.EvidenceValidation=&validation
 }
 return out
}

// Reuse the existing bounded boot dossier, then check the original numeric
// marker records. Receipt availability does not establish marker relevance.
func reviewCollectionEvidence(d Device,w restartknowledge.ClusterWorkspace,item restartknowledge.TrackedCollection,receipt restartknowledge.CollectionReceiptReview,now time.Time) restartknowledge.CollectionEvidenceReview {
 var rows []restartknowledge.Signature
 records:=[]restartknowledge.CollectionRecord{}
 associations:=false
 if (receipt.Status=="post_request_snapshot_available"||receipt.Status=="post_request_context_marker_review_required")&&d.Reliability!=nil{
  p:=d.Reliability
  report:=makeRestartInvestigation(d,UnifiedDiagnosticReport{Coverage:[]UnifiedDiagnosticCoverage{{Stream:"system",Status:w.Source}}},now)
  rows,associations=restartBaselineRows(report,p.Snapshot.CollectedAt.Add(-24*time.Hour-time.Nanosecond),p.Snapshot.CollectedAt)
  for _,e:=range p.Snapshot.Events{
   kind:=eventKind(e.Provider,e.EventID)
   if kind=="boot_marker"{
    records=append(records,restartknowledge.CollectionRecord{Record:e.RecordID,At:e.At,Kind:"boot"})
   }else if (kind=="unclean_marker"||kind=="bugcheck_marker")&&e.Bugcheck!=nil&&*e.Bugcheck!=0{
    records=append(records,restartknowledge.CollectionRecord{Record:e.RecordID,At:e.At,Kind:"marker",Code:*e.Bugcheck})
   }
  }
 }
 return restartknowledge.ReviewCollectionEvidence(w.Code,item.OpenedAt,receipt,associations,rows,records,now)
}
