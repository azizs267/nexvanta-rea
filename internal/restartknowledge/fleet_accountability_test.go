package restartknowledge

import (
 "encoding/json"
 "fmt"
 "strings"
 "testing"
 "time"
)

func TestFleetAccountability(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:=func(i int)string{return fmt.Sprintf("00000000-0000-0000-0000-%012d",i)}
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n.Add(-8*24*time.Hour),Revision:4,Reviews:[]WorkspaceReview{{2,n.Add(-7*24*time.Hour),id(1),"follow_up_requested"},{3,n.Add(-24*time.Hour),id(2),"follow_up_requested"},{4,n.Add(-time.Hour),id(3),"follow_up_requested"}}}
 tasks:=[]FollowupTask{{Device:id(1),Status:"task_not_retained"},{Device:id(2),Status:"task_not_retained"},{Device:id(3),Status:"task_not_retained"}}
 f:=ReviewFollowups(w,tasks,n)
 a:=ReviewAccountability(w,f,n)
 // Acknowledged request 1, changed reason for request 2, unacknowledged 3.
 w.Acknowledgements=[]Acknowledgement{{nil,a.Rows[0].EvidenceContext,1,id(1),2,a.Rows[0].Context,"team-1",n},{nil,"",2,id(2),3,"action_not_reported","team-2",n}}
 other:=w;other.Source="synthetic";other.Code=292
 other.Acknowledgements=append([]Acknowledgement{},w.Acknowledgements...);other.Acknowledgements[0].EvidenceContext=evidenceContext(other,f.Rows[0])
 in:=[]OutcomeInput{{other,f},{w,f}}
 r:=SummarizeFleetAccountability(in,n)
 if r.Status!="review_available"||len(r.Sources)!=2||len(r.Workspaces)!=2||r.Workspaces[0].Code!=159{t.Fatal(r)}
 for _,s:=range r.Sources{if s.Requests!=3||s.Acknowledged!=1||s.Changed!=1||s.Unacknowledged!=1||s.Pending24h!=1||s.Pending7d!=0||s.OldestPendingHours!=24||s.OwnerTotal!=1||s.Owners[0].Owner!="team-1"||s.Owners[0].Requests!=1{t.Fatal(s)}}
 raw,_:=json.Marshal(r);rev,_:=json.Marshal(SummarizeFleetAccountability([]OutcomeInput{in[1],in[0]},n));if string(raw)!=string(rev)||strings.Contains(string(raw),id(1))||strings.Contains(string(raw),"team-2"){t.Fatal(string(raw))}
 for _,tc:=range []struct{name string;inputs []OutcomeInput;at time.Time}{
  {"duplicate",[]OutcomeInput{in[0],in[0]},n},
  {"bad time",in,time.Time{}},
  {"bad report",[]OutcomeInput{{w,FollowupReport{}}},n},
 }{t.Run(tc.name,func(t *testing.T){v:=SummarizeFleetAccountability(tc.inputs,tc.at);if v.Status!="invalid_workspace_context"||len(v.Sources)!=0||len(v.Workspaces)!=0{t.Fatal(v)}})}
 if v:=SummarizeFleetAccountability(nil,n);v.Status!="no_followup_requests"||len(v.Sources)!=2{t.Fatal(v)}
}

func TestFleetAccountabilityOutsideQueue(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);at:=n.Add(-7*24*time.Hour)
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:at,Revision:1}
 tasks:=[]FollowupTask{}
 for i:=1;i<=25;i++{id:=fmt.Sprintf("00000000-0000-0000-0000-%012d",i);w.Revision++;w.Reviews=append(w.Reviews,WorkspaceReview{w.Revision,at,id,"follow_up_requested"});tasks=append(tasks,FollowupTask{Device:id,Status:"task_not_retained"})}
 f:=ReviewFollowups(w,tasks,n)
 q:=ReviewAccountability(w,f,n);if len(q.Rows)!=20{t.Fatal(q)}
 r:=SummarizeFleetAccountability([]OutcomeInput{{w,f}},n);s:=r.Sources[0]
 if s.Requests!=25||s.OutsideQueue!=5||s.Unacknowledged!=25||s.Pending24h!=25||s.Pending7d!=25||s.OldestPendingHours!=168{t.Fatal(s)}
}
