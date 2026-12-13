package restartknowledge

import (
 "testing"
 "time"
)

func TestAcknowledgementEvidenceChanges(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 task:=FollowupTask{Device:id,Status:"task_available",TaskID:id,Stage:"investigating",Revision:2,LastActivity:n,Reassessment:"not_awaiting"}
 f:=ReviewFollowups(w,[]FollowupTask{task},n)
 f.Rows[0].EvidenceGeneration="snapshot-one"
 r:=ReviewAccountability(w,f,n)
 row:=r.Rows[0]
 in:=AcknowledgeRequest{row.EvidenceContext,0,id,2,row.Context,"team-1"}
 next,code:=AcknowledgeEscalation(w,f,in,n)
 if code!=200||ReviewAccountability(next,f,n.Add(time.Minute)).Rows[0].Status!="acknowledged"{t.Fatal(code,next)}
 for _,tc:=range []struct{name string;change func(*FollowupRow)}{
  {"new generation",func(r *FollowupRow){r.EvidenceGeneration="snapshot-two"}},
  {"generation unavailable",func(r *FollowupRow){r.EvidenceGeneration=""}},
  {"task revision",func(r *FollowupRow){r.TaskRevision++}},
  {"task identity",func(r *FollowupRow){r.TaskID="00000000-0000-0000-0000-000000000002"}},
 }{t.Run(tc.name,func(t *testing.T){
  v:=f;v.Rows=append([]FollowupRow{},f.Rows...);tc.change(&v.Rows[0]);r:=ReviewAccountability(next,v,n)
  if r.Rows[0].Status!="review_changed"||r.Rows[0].ChangeReason!="evidence_changed"||r.Rows[0].Current!=nil||r.Rows[0].EvidenceContext==row.EvidenceContext{t.Fatal(r)}
  stale:=in;stale.ExpectedRevision=1
  if _,c:=AcknowledgeEscalation(next,v,stale,n);c!=409{t.Fatal(c)}
  stale.EvidenceContext=r.Rows[0].EvidenceContext
  if w,c:=AcknowledgeEscalation(next,v,stale,n);c!=200||ReviewAccountability(w,v,n).Rows[0].Status!="acknowledged"{t.Fatal(c,w)}
 })}
 legacy:=next;legacy.Acknowledgements=append([]Acknowledgement{},next.Acknowledgements...);legacy.Acknowledgements[0].EvidenceContext="";legacy.Acknowledgements[0].Baseline=nil
 if r:=ReviewAccountability(legacy,f,n);r.Rows[0].ChangeReason!="legacy_evidence_context_unavailable"||r.Rows[0].Current!=nil{t.Fatal(r)}
 legacy.Acknowledgements[0].EvidenceContext="bad"
 if ValidWorkspace(legacy,n){t.Fatal("invalid fingerprint accepted")}
 in.EvidenceContext=""
 if _,c:=AcknowledgeEscalation(w,f,in,n);c!=422{t.Fatal(c)}
}
