package restartknowledge

import (
 "testing"
 "time"
)

func TestCollectionReceiptCorrelation(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:="00000000-0000-0000-0000-000000000001"
 item:=TrackedCollection{CollectionID:1,Device:id,Kind:"refresh_system",OpenedAt:n.Add(-5*time.Minute),CurrentRequest:true,Stage:"requested"}
 receipt:=SystemReceipt{id,"native",n.Add(-2*time.Minute),n.Add(-time.Minute)}
 for _,tc:=range []struct{name string;change func(*TrackedCollection,*SystemReceipt);available,missing bool;status string;timestamps bool}{
  {"post request",func(*TrackedCollection,*SystemReceipt){},true,false,"post_request_snapshot_available",true},
  {"equal collection",func(i *TrackedCollection,r *SystemReceipt){r.CollectedAt=i.OpenedAt},true,false,"snapshot_not_strictly_post_request",true},
  {"late receipt old collection",func(i *TrackedCollection,r *SystemReceipt){r.CollectedAt=i.OpenedAt.Add(-time.Minute)},true,false,"snapshot_not_strictly_post_request",true},
  {"wrong source",func(i *TrackedCollection,r *SystemReceipt){r.Source="synthetic"},true,false,"invalid_context",false},
  {"wrong endpoint",func(i *TrackedCollection,r *SystemReceipt){r.Device="other"},true,false,"invalid_context",false},
  {"future receipt",func(i *TrackedCollection,r *SystemReceipt){r.ReceivedAt=n.Add(time.Second)},true,false,"invalid_context",false},
  {"reverse timing",func(i *TrackedCollection,r *SystemReceipt){r.ReceivedAt=r.CollectedAt.Add(-time.Second)},true,false,"invalid_context",false},
  {"stale collection",func(i *TrackedCollection,r *SystemReceipt){r.CollectedAt=n.Add(-16*time.Minute)},true,false,"invalid_context",false},
  {"no eligible snapshot",func(*TrackedCollection,*SystemReceipt){},true,true,"eligible_snapshot_unavailable",false},
  {"disabled",func(*TrackedCollection,*SystemReceipt){},false,false,"endpoint_unavailable",false},
  {"superseded",func(i *TrackedCollection,r *SystemReceipt){i.CurrentRequest=false},true,false,"superseded_request",false},
  {"marker review",func(i *TrackedCollection,r *SystemReceipt){i.Kind="system_marker_time"},true,false,"post_request_context_marker_review_required",true},
  {"manual review",func(i *TrackedCollection,r *SystemReceipt){i.Kind="crash_metadata"},true,false,"manual_evidence_review_required",false},
  {"reported review not actual receipt",func(i *TrackedCollection,r *SystemReceipt){i.Stage="review_reported"},true,true,"eligible_snapshot_unavailable",false},
 }{t.Run(tc.name,func(t *testing.T){i,r:=item,receipt;tc.change(&i,&r);p:=&r;if tc.missing{p=nil};v:=CorrelateCollectionReceipt("native",i,tc.available,p,n);if v.Status!=tc.status||(v.CollectedAt!=nil)!=tc.timestamps||(v.ReceivedAt!=nil)!=tc.timestamps||i.Stage==""{t.Fatal(v)}})}
}
