package restartknowledge

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestFleetReadiness(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);opened:=n.Add(-5*time.Minute);id:="00000000-0000-0000-0000-000000000001"
 makeInput:=func(source string,code uint32,supported bool)ReadinessInput{
  w:=ClusterWorkspace{Source:source,Code:code,OpenedAt:opened,Revision:2,Reviews:[]WorkspaceReview{{2,opened,id,"follow_up_requested"}}}
  f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},opened)
  if supported{
   row:=ReviewAccountability(w,f,opened).Rows[0]
   req:=CollectionRequest{0,"request",0,id,2,"refresh_system",row.EvidenceContext}
   next,c:=ChangeCollectionTracking(w,f,req,opened);if c!=200{t.Fatal(c)};w=next
   req.ExpectedRevision=1;req.Action="report_gap";req.CollectionID=1
   next,c=ChangeCollectionTracking(w,f,req,opened);if c!=200{t.Fatal(c)};w=next
   f.Rows[0].EvidenceGeneration="fresh"
  }
  tr:=ReviewCollectionTracking(w,f,n)
  if supported{at:=n.Add(-time.Minute);tr.Items[0].ReceiptReview=&CollectionReceiptReview{Status:"post_request_snapshot_available",CollectedAt:&at,ReceivedAt:&n};tr.Items[0].EvidenceValidation=&CollectionEvidenceReview{Status:"selected_code_not_observed_unverified",Code:code}}
  return ReadinessInput{OutcomeInput{w,f},tr}
 }
 a,b,c:=makeInput("native",159,true),makeInput("native",292,false),makeInput("synthetic",159,false)
 r:=SummarizeFleetReadiness([]ReadinessInput{a,b,c},n)
 if r.Status!="requirements_pending"||r.DistinctPendingDevices!=1||len(r.Sources)!=2||len(r.Workspaces)!=3||r.Workspaces[0].Code!=292{t.Fatal(r)}
 s:=r.Sources[0];if s.Total!=2||s.Supported!=1||s.Pending!=1||s.NotRequested!=1||s.ReportedGap!=1||s.DistinctPendingDevices!=1{t.Fatal(s)}
 if s:=r.Sources[1];s.Total!=1||s.Pending!=1||s.DistinctPendingDevices!=1{t.Fatal(s)}
 raw,_:=json.Marshal(r);reverse,_:=json.Marshal(SummarizeFleetReadiness([]ReadinessInput{c,b,a},n));if string(raw)!=string(reverse)||strings.Contains(string(raw),id){t.Fatal(string(raw))}
 for _,tc:=range []struct{name string;inputs []ReadinessInput;status string}{
  {"supported",[]ReadinessInput{a},"bounded_requirements_supported"},
  {"empty",nil,"no_requirements_identified"},
  {"duplicate",[]ReadinessInput{a,a},"invalid_workspace_context"},
  {"bad tracking",[]ReadinessInput{{a.OutcomeInput,CollectionTracking{}}},"invalid_workspace_context"},
 }{t.Run(tc.name,func(t *testing.T){v:=SummarizeFleetReadiness(tc.inputs,n);if v.Status!=tc.status{t.Fatal(v)};if tc.status=="invalid_workspace_context"&&(len(v.Sources)!=0||len(v.Workspaces)!=0){t.Fatal(v)}})}
}

func TestReadinessCountPartition(t *testing.T){
 var c ReadinessCounts
 for _,status:=range []string{"supported_for_bounded_review","not_requested","awaiting_eligible_snapshot","association_unresolved","selected_marker_unavailable","manual_review_required","endpoint_unavailable","validation_unavailable"}{if !countReadiness(&c,ReadinessRequirement{Status:status}){t.Fatal(status)}}
 if c.Total!=8||c.Supported!=1||c.Pending!=7||c.NotRequested!=1||c.AwaitingSnapshot!=1||c.AssociationGap!=1||c.MarkerUnavailable!=1||c.ManualReview!=1||c.EndpointUnavailable!=1||c.ValidationUnavailable!=1{t.Fatal(c)}
}
