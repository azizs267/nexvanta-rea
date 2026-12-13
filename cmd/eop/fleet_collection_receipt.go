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
 }
 return out
}
