package restartknowledge

import (
 "testing"
 "time"
)

func TestCollectionEvidenceValidation(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);opened:=n.Add(-5*time.Minute);collected:=n.Add(-time.Minute)
 receipt:=CollectionReceiptReview{Status:"post_request_snapshot_available",CollectedAt:&collected,ReceivedAt:&n}
 rows:=[]Signature{{159,1,[]uint64{2,3}},{292,4,[]uint64{5}}}
 records:=[]CollectionRecord{{1,n.Add(-2*time.Minute),"boot",0},{2,n.Add(-6*time.Minute),"marker",159},{3,opened,"marker",159},{4,n.Add(-2*time.Minute),"boot",0},{5,n.Add(-2*time.Minute),"marker",292}}
 for _,tc:=range []struct{name string;code uint32;change func(*CollectionReceiptReview,*[]Signature,*[]CollectionRecord);associated bool;status string;matches,boots,markers int}{
  {"historical markers later boot",159,func(*CollectionReceiptReview,*[]Signature,*[]CollectionRecord){},true,"selected_code_references_available",1,1,0},
  {"later marker",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){(*r)[1].At=n.Add(-3*time.Minute)},true,"selected_code_references_available",1,1,1},
  {"other code excluded",26,func(*CollectionReceiptReview,*[]Signature,*[]CollectionRecord){},true,"selected_code_not_observed_unverified",0,0,0},
  {"empty dossier",159,func(_ *CollectionReceiptReview,s *[]Signature,_ *[]CollectionRecord){*s=nil},true,"selected_code_not_observed_unverified",0,0,0},
  {"association conflict",159,func(*CollectionReceiptReview,*[]Signature,*[]CollectionRecord){},false,"association_unresolved",0,0,0},
  {"missing record",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){*r=(*r)[:4]},true,"invalid_evidence_context",0,0,0},
  {"wrong code",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){(*r)[1].Code=292},true,"invalid_evidence_context",0,0,0},
  {"duplicate identity",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){(*r)[4].Record=2},true,"invalid_evidence_context",0,0,0},
  {"future marker",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){(*r)[1].At=n},true,"invalid_evidence_context",0,0,0},
  {"old boot",159,func(_ *CollectionReceiptReview,_ *[]Signature,r *[]CollectionRecord){(*r)[0].At=n.Add(-25*time.Hour)},true,"invalid_evidence_context",0,0,0},
  {"old receipt",159,func(r *CollectionReceiptReview,_ *[]Signature,_ *[]CollectionRecord){r.CollectedAt=&opened},true,"invalid_evidence_context",0,0,0},
  {"manual request",159,func(r *CollectionReceiptReview,_ *[]Signature,_ *[]CollectionRecord){r.Status="manual_evidence_review_required"},true,"manual_review_required",0,0,0},
  {"unavailable receipt",159,func(r *CollectionReceiptReview,_ *[]Signature,_ *[]CollectionRecord){r.Status="eligible_snapshot_unavailable"},true,"receipt_not_eligible",0,0,0},
  {"cross boot overlap",159,func(_ *CollectionReceiptReview,s *[]Signature,_ *[]CollectionRecord){(*s)[1].BootRecord=1},true,"invalid_evidence_context",0,0,0},
 }{t.Run(tc.name,func(t *testing.T){r:=receipt;s:=append([]Signature{},rows...);events:=append([]CollectionRecord{},records...);tc.change(&r,&s,&events);v:=ReviewCollectionEvidence(tc.code,opened,r,tc.associated,s,events,n);if v.Status!=tc.status||v.MatchingBoots!=tc.matches||v.PostRequestBoots!=tc.boots||v.PostRequestMarkers!=tc.markers||v.Check==""{t.Fatal(v)}})}
}
