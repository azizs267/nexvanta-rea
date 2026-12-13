package restartknowledge

import (
 "testing"
 "time"
)

func TestInvestigationReadiness(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);opened:=n.Add(-5*time.Minute);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:opened,Revision:2,Reviews:[]WorkspaceReview{{2,opened,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},opened)
 tr:=ReviewCollectionTracking(w,f,opened)
 r:=ReviewInvestigationReadiness(w,f,tr,opened)
 if r.Pending!=1||r.Items[0].Status!="not_requested"{t.Fatal(r)}
 row:=ReviewAccountability(w,f,opened).Rows[0]
 in:=CollectionRequest{0,"request",0,id,2,"refresh_system",row.EvidenceContext}
 w,c:=ChangeCollectionTracking(w,f,in,opened);if c!=200{t.Fatal(c)}
 tr=ReviewCollectionTracking(w,f,n)
 r=ReviewInvestigationReadiness(w,f,tr,n)
 if r.Pending!=1||r.Items[0].Status!="validation_unavailable"{t.Fatal(r)}
 f.Rows[0].EvidenceGeneration="fresh"
 tr=ReviewCollectionTracking(w,f,n)
 at:=n.Add(-time.Minute)
 tr.Items[0].ReceiptReview=&CollectionReceiptReview{Status:"post_request_snapshot_available",CollectedAt:&at,ReceivedAt:&n}
 tr.Items[0].EvidenceValidation=&CollectionEvidenceReview{Status:"selected_code_not_observed_unverified",Code:159}
 r=ReviewInvestigationReadiness(w,f,tr,n)
 if r.Status!="bounded_requirements_supported"||r.Supported!=1||r.Items[0].Recommended||r.Items[0].Stage!="requested"{t.Fatal(r)}
 for _,tc:=range []struct{name string;change func(*TrackedCollection);status string}{
  {"association gap",func(v *TrackedCollection){v.EvidenceValidation.Status="association_unresolved"},"association_unresolved"},
  {"old receipt",func(v *TrackedCollection){v.ReceiptReview.CollectedAt=&opened},"validation_unavailable"},
  {"wrong code",func(v *TrackedCollection){v.EvidenceValidation.Code=292},"validation_unavailable"},
  {"bad count",func(v *TrackedCollection){v.EvidenceValidation.MatchingBoots=33},"validation_unavailable"},
  {"missing projection",func(v *TrackedCollection){v.ReceiptReview=nil},"validation_unavailable"},
  {"tampered lifecycle",func(v *TrackedCollection){v.Stage="review_reported"},"invalid_context"},
 }{t.Run(tc.name,func(t *testing.T){v:=tr;v.Items=append([]TrackedCollection{},tr.Items...);a,b:=*v.Items[0].ReceiptReview,*v.Items[0].EvidenceValidation;v.Items[0].ReceiptReview=&a;v.Items[0].EvidenceValidation=&b;tc.change(&v.Items[0]);r:=ReviewInvestigationReadiness(w,f,v,n);if tc.status=="invalid_context"{if r.Status!=tc.status||len(r.Items)!=0{t.Fatal(r)}}else if r.Pending!=1||r.Items[0].Status!=tc.status{t.Fatal(r)}})}
 in.ExpectedRevision=1;in.Action="report_received";in.CollectionID=1
 w,c=ChangeCollectionTracking(w,f,in,n);if c!=200{t.Fatal(c)}
 in.ExpectedRevision=2;in.Action="report_reviewed"
 w,c=ChangeCollectionTracking(w,f,in,n);if c!=200{t.Fatal(c)}
 r=ReviewInvestigationReadiness(w,f,ReviewCollectionTracking(w,f,n),n)
 if r.Pending!=1||r.Items[0].Stage!="review_reported"{t.Fatal(r)}
}
