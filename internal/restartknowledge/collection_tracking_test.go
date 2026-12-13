package restartknowledge

import (
 "encoding/json"
 "testing"
 "time"
)

func TestCollectionTrackingLifecycle(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 row:=ReviewAccountability(w,f,n).Rows[0]
 in:=CollectionRequest{0,"request",0,id,2,"refresh_system",row.EvidenceContext}
 next,code:=ChangeCollectionTracking(w,f,in,n)
 if code!=200||len(w.CollectionHistory)!=0||len(next.CollectionHistory)!=1{t.Fatal(code,next)}
 r:=ReviewCollectionTracking(next,f,n)
 if r.Requested!=1||r.Revision!=1||r.Items[0].Stage!="requested"||r.Items[0].SystemSnapshotAvailable{t.Fatal(r)}
 for _,tc:=range []struct{name string;mutate func(*CollectionRequest);code int}{
  {"stale",func(v *CollectionRequest){},409},
  {"duplicate",func(v *CollectionRequest){v.ExpectedRevision=1},409},
  {"unrecommended",func(v *CollectionRequest){v.ExpectedRevision=1;v.Kind="crash_metadata"},409},
  {"stale evidence",func(v *CollectionRequest){v.ExpectedRevision=1;v.EvidenceContext="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},409},
  {"invalid kind",func(v *CollectionRequest){v.Kind="dump_upload"},422},
  {"unknown action",func(v *CollectionRequest){v.Action="execute"},422},
  {"wrong collection id",func(v *CollectionRequest){v.ExpectedRevision=1;v.Action="report_received";v.CollectionID=2},409},
  {"review before receipt",func(v *CollectionRequest){v.ExpectedRevision=1;v.Action="report_reviewed";v.CollectionID=1},409},
 }{t.Run(tc.name,func(t *testing.T){v:=in;tc.mutate(&v);got,c:=ChangeCollectionTracking(next,f,v,n);if c!=tc.code||len(got.CollectionHistory)!=1{t.Fatal(c,got)}})}
 f.Rows[0].EvidenceGeneration="generation-one"
 r=ReviewCollectionTracking(next,f,n)
 if r.Requested!=1||!r.Items[0].EvidenceChanged||!r.Items[0].SystemSnapshotAvailable{t.Fatal(r)}
 in.ExpectedRevision=1;in.Action="report_received";in.CollectionID=1
 received,c:=ChangeCollectionTracking(next,f,in,n);if c!=200||ReviewCollectionTracking(received,f,n).Received!=1{t.Fatal(c,received)}
 in.ExpectedRevision=2;in.Action="report_reviewed"
 reviewed,c:=ChangeCollectionTracking(received,f,in,n);if c!=200||ReviewCollectionTracking(reviewed,f,n).Reviewed!=1{t.Fatal(c,reviewed)}
 in.ExpectedRevision=3;in.Action="report_gap"
 if _,c:=ChangeCollectionTracking(reviewed,f,in,n);c!=409{t.Fatal(c)}
 raw,e:=json.Marshal(reviewed);if e!=nil{t.Fatal(e)};var restored ClusterWorkspace
 if json.Unmarshal(raw,&restored)!=nil||!ValidWorkspace(restored,n){t.Fatal("round trip")}
 restored.Revision++;restored.Reviews=append(restored.Reviews,WorkspaceReview{3,n,id,"follow_up_requested"})
 newer:=ReviewFollowups(restored,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 r=ReviewCollectionTracking(restored,newer,n);if r.Superseded!=1||r.Reviewed!=0||r.Items[0].CurrentRequest{t.Fatal(r)}
 if _,c:=ChangeCollectionTracking(restored,newer,in,n);c!=409{t.Fatal(c)}
 restored.CollectionHistory[1].Kind="crash_metadata"
 if ValidWorkspace(restored,n){t.Fatal("tampered history accepted")}
}

func TestCollectionGap(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 r:=ReviewAccountability(w,f,n).Rows[0]
 in:=CollectionRequest{0,"request",0,id,2,"refresh_system",r.EvidenceContext}
 next,c:=ChangeCollectionTracking(w,f,in,n);if c!=200{t.Fatal(c)}
 in.ExpectedRevision=1;in.Action="report_gap";in.CollectionID=1
 next,c=ChangeCollectionTracking(next,f,in,n);if c!=200||ReviewCollectionTracking(next,f,n).Gaps!=1{t.Fatal(c,next)}
 in.ExpectedRevision=2;in.Action="request";in.CollectionID=0
 if _,c=ChangeCollectionTracking(next,f,in,n);c!=409{t.Fatal(c)}
}
