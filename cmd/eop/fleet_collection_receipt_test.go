package main

import (
 "bytes"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestFleetCollectionReceiptCorrelation(t *testing.T){
 n:=time.Now().UTC();opened:=n.Add(-5*time.Minute);id:=uuid()
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:opened,Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:opened,Device:id,Finding:"follow_up_requested"}}}
 s:=State{Devices:map[string]Device{id:{ID:id}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 initial:=workspaceReport(s,sel,opened)
 if initial.ActionPlan==nil||initial.ActionPlan.Ready!=1||initial.ActionPlan.Items[0].Kind!="refresh_system"{t.Fatal(initial.ActionPlan)}
 row:=initial.Accountability.Rows[0]
 in:=restartknowledge.CollectionRequest{ExpectedRevision:0,Action:"request",Device:id,RequestRevision:2,Kind:"refresh_system",EvidenceContext:row.EvidenceContext}
 next,out,code:=applyFleetCollectionTracking(s,sel,in,opened)
 if code!=200||out.Items[0].ReceiptReview==nil||out.Items[0].ReceiptReview.Status!="eligible_snapshot_unavailable"{t.Fatal(code,out)}
 d:=next.Devices[id]
 at:=opened.Add(-time.Minute);bc:=uint32(159);e:=unclean(2,at);e.Bugcheck=&bc
 d.Reliability=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,at,[]ReliabilityEvent{boot(1,at),e},false},n}
 next.Devices[id]=d
 r:=workspaceReport(next,sel,n)
 if r.CollectionTracking.Items[0].ReceiptReview.Status!="snapshot_not_strictly_post_request"{t.Fatal(r.CollectionTracking)}
 d.Reliability.Snapshot.CollectedAt=n.Add(-time.Minute)
 next.Devices[id]=d
 r=workspaceReport(next,sel,n)
 item:=r.CollectionTracking.Items[0]
 if item.ReceiptReview.Status!="post_request_snapshot_available"||item.Stage!="requested"||r.CollectionTracking.Requested!=1{t.Fatal(item)}
 if v:=item.EvidenceValidation;v==nil||v.Status!="selected_code_references_available"||v.MatchingBoots!=1||v.PostRequestBoots!=0||v.PostRequestMarkers!=0{t.Fatal(v)}
 if r.Readiness==nil||r.Readiness.Status!="bounded_requirements_supported"||r.Readiness.Supported!=1||r.Readiness.Pending!=0||r.Readiness.Items[0].Stage!="requested"{t.Fatal(r.Readiness)}
 if r.ActionPlan==nil||r.ActionPlan.Status!="no_pending_requirements"||r.ActionPlan.Total!=0{t.Fatal(r.ActionPlan)}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,r);e!=nil||!strings.Contains(html.String(),"Investigation action sequence")||!strings.Contains(html.String(),"Investigation readiness")||!strings.Contains(html.String(),"supported_for_bounded_review")||!strings.Contains(html.String(),"Evidence quality")||!strings.Contains(html.String(),"selected_code_references_available")||!strings.Contains(html.String(),"Receipt correlation")||!strings.Contains(html.String(),"post_request_snapshot_available"){t.Fatal(e,html.String())}
 d.Reliability.Snapshot.Source=sourceWindows
 next.Devices[id]=d
 if v:=workspaceReport(next,sel,n).CollectionTracking.Items[0].ReceiptReview;v.Status!="eligible_snapshot_unavailable"||v.ReceivedAt!=nil{t.Fatal(v)}
}
