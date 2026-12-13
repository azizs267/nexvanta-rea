package restartknowledge

import (
 "encoding/json"
 "fmt"
 "testing"
 "time"
)

func TestFleetCoordination(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 makeInput:=func(source string,code uint32,device string,requested bool)ReadinessInput{
  w:=ClusterWorkspace{Source:source,Code:code,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,device,"follow_up_requested"}}}
  f:=ReviewFollowups(w,[]FollowupTask{{Device:device,Status:"task_not_retained"}},n)
  if requested{
   r:=ReviewAccountability(w,f,n).Rows[0]
   next,c:=ChangeCollectionTracking(w,f,CollectionRequest{0,"request",0,device,2,"refresh_system",r.EvidenceContext},n);if c!=200{t.Fatal(c)};w=next
  }
  tr:=ReviewCollectionTracking(w,f,n)
  if requested{tr.Items[0].ReceiptReview=&CollectionReceiptReview{Status:"eligible_snapshot_unavailable"};tr.Items[0].EvidenceValidation=&CollectionEvidenceReview{Code:code,Status:"receipt_not_eligible"}}
  return ReadinessInput{OutcomeInput{w,f},tr}
 }
 a,b,c:=makeInput("native",159,id,false),makeInput("native",292,id,false),makeInput("synthetic",159,id,false)
 d,e:=makeInput("native",26,id,true),makeInput("native",80,id,true)
 f:=makeInput("native",81,"00000000-0000-0000-0000-000000000002",false)
 inputs:=[]ReadinessInput{a,b,c,d,e,f}
 r:=CoordinateFleetInvestigations(inputs,n)
 if r.Status!="shared_review_available"||r.Pending!=6||r.Ready!=6||r.Deferred!=0||r.SharedGroups!=2||r.SharedActions!=4||r.Omitted!=0||len(r.Groups)!=2{t.Fatal(r)}
 if g:=r.Groups[0];g.Source!="native"||g.Device!=id||g.Action!="review_collection_recommendation"||g.References[0].Code!=159||g.References[1].Code!=292||g.References[0].CollectionID!=0{t.Fatal(g)}
 if g:=r.Groups[1];g.Action!="review_snapshot_availability"||g.References[0].Code!=26||g.References[1].Code!=80||g.References[0].CollectionID!=1{t.Fatal(g)}
 raw,_:=json.Marshal(r);rev,_:=json.Marshal(CoordinateFleetInvestigations([]ReadinessInput{f,e,d,c,b,a},n));if string(raw)!=string(rev){t.Fatal(string(raw),string(rev))}
 for _,tc:=range []struct{name string;in []ReadinessInput;status string}{
  {"cross source",[]ReadinessInput{a,c},"no_shared_review_groups"},
  {"different action",[]ReadinessInput{a,d},"no_shared_review_groups"},
  {"different endpoint",[]ReadinessInput{a,f},"no_shared_review_groups"},
  {"duplicate workspace",[]ReadinessInput{a,a},"invalid_workspace_context"},
  {"bad tracking",[]ReadinessInput{{a.OutcomeInput,CollectionTracking{}}},"invalid_workspace_context"},
  {"empty",nil,"no_shared_review_groups"},
 }{t.Run(tc.name,func(t *testing.T){v:=CoordinateFleetInvestigations(tc.in,n);if v.Status!=tc.status||len(v.Groups)!=0{t.Fatal(v)}})}
}

func TestCoordinationFullProjection(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 inputs:=[]ReadinessInput{}
 for _,code:=range []uint32{159,292}{
  w:=ClusterWorkspace{Source:"native",Code:code,OpenedAt:n,Revision:1}
  tasks:=[]FollowupTask{}
  for i:=1;i<=40;i++{id:=fmt.Sprintf("00000000-0000-0000-0000-%012d",i);w.Revision++;w.Reviews=append(w.Reviews,WorkspaceReview{w.Revision,n,id,"follow_up_requested"});tasks=append(tasks,FollowupTask{Device:id,Status:"task_not_retained"})}
  f:=ReviewFollowups(w,tasks,n);tr:=ReviewCollectionTracking(w,f,n)
  inputs=append(inputs,ReadinessInput{OutcomeInput{w,f},tr})
 }
 r:=CoordinateFleetInvestigations(inputs,n)
 if r.Pending!=80||r.Ready!=80||r.SharedGroups!=40||r.SharedActions!=80||r.Omitted!=20||len(r.Groups)!=20{t.Fatal(r)}
}
