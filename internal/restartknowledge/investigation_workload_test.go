package restartknowledge

import (
 "encoding/json"
 "fmt"
 "strings"
 "testing"
 "time"
)

func TestInvestigationWorkload(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 makeInput:=func(source string,code uint32,mode string)ReadinessInput{
  w:=ClusterWorkspace{Source:source,Code:code,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
  f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
  if mode!="none"{
   r:=ReviewAccountability(w,f,n).Rows[0]
   next,c:=AcknowledgeEscalation(w,f,AcknowledgeRequest{r.EvidenceContext,0,id,2,r.Context,"team-1"},n);if c!=200{t.Fatal(c)};w=next
   if mode=="changed"{f.Rows[0].EvidenceGeneration="fresh";f.Rows[0].EvidenceGeneration="";w.Acknowledgements[0].EvidenceContext=strings.Repeat("a",64);w.Acknowledgements[0].Baseline=nil}
  }
  return ReadinessInput{OutcomeInput{w,f},ReviewCollectionTracking(w,f,n)}
 }
 a,b,c:=makeInput("native",159,"current"),makeInput("native",292,"changed"),makeInput("synthetic",159,"none")
 r:=SummarizeInvestigationWorkload([]ReadinessInput{a,b,c},n)
 if r.Status!="review_available"||r.Pending!=3||r.Ready!=3||r.Deferred!=0||r.SharedGroups!=1||r.SharedActions!=2||len(r.Sources)!=2{t.Fatal(r)}
 s:=r.Sources[0];if s.Pending!=2||s.CurrentOwner.Pending!=1||s.ChangedOwner.Pending!=1||s.NoOwner.Pending!=0||s.OwnerTotal!=1||s.Owners[0].Owner!="team-1"||s.Owners[0].Ready!=1{t.Fatal(s)}
 if s:=r.Sources[1];s.NoOwner.Pending!=1||s.OwnerTotal!=0||s.CurrentOwner.Pending!=0{t.Fatal(s)}
 raw,_:=json.Marshal(r);rev,_:=json.Marshal(SummarizeInvestigationWorkload([]ReadinessInput{c,b,a},n));if string(raw)!=string(rev)||strings.Contains(string(raw),id){t.Fatal(string(raw))}
 for _,tc:=range []struct{name string;inputs []ReadinessInput;status string}{
  {"duplicate",[]ReadinessInput{a,a},"invalid_workspace_context"},
  {"bad tracking",[]ReadinessInput{{a.OutcomeInput,CollectionTracking{}}},"invalid_workspace_context"},
  {"empty",nil,"no_pending_actions"},
  {"changed only",[]ReadinessInput{b},"review_available"},
  {"current only",[]ReadinessInput{a},"review_available"},
  {"missing only",[]ReadinessInput{c},"review_available"},
 }{t.Run(tc.name,func(t *testing.T){v:=SummarizeInvestigationWorkload(tc.inputs,n);if v.Status!=tc.status{t.Fatal(v)};if tc.status=="invalid_workspace_context"&&(len(v.Sources)!=0||v.Pending!=0){t.Fatal(v)}})}
}

func TestInvestigationWorkloadOwnerLimit(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:1}
 tasks:=[]FollowupTask{}
 for i:=1;i<=25;i++{id:=fmt.Sprintf("00000000-0000-0000-0000-%012d",i);w.Revision++;w.Reviews=append(w.Reviews,WorkspaceReview{w.Revision,n,id,"follow_up_requested"});tasks=append(tasks,FollowupTask{Device:id,Status:"task_not_retained"})}
 f:=ReviewFollowups(w,tasks,n)
 for _,r:=range reviewAccountability(w,f,n,WorkspaceReviewLimit).Rows{
  w.Acknowledgements=append(w.Acknowledgements,Acknowledgement{EvidenceContext:r.EvidenceContext,Revision:len(w.Acknowledgements)+1,Device:r.Device,RequestRevision:r.RequestRevision,Context:r.Context,Owner:fmt.Sprintf("team-%02d",r.RequestRevision),At:n})
 }
 v:=SummarizeInvestigationWorkload([]ReadinessInput{{OutcomeInput{w,f},ReviewCollectionTracking(w,f,n)}},n);s:=v.Sources[0]
 if v.Pending!=25||s.CurrentOwner.Pending!=25||s.OwnerTotal!=25||s.OwnerOmitted!=5||len(s.Owners)!=20||s.OmittedOwnerActions.Pending!=5||s.OmittedOwnerActions.Ready!=5{t.Fatal(v)}
}
