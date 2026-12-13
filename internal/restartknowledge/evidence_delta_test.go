package restartknowledge

import (
 "encoding/json"
 "testing"
 "time"
)

func TestEvidenceDelta(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:="00000000-0000-0000-0000-000000000001"
 req:=n.Add(-time.Hour);at:=n.Add(-time.Minute)
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:req,Revision:2,Reviews:[]WorkspaceReview{{2,req,id,"follow_up_requested"}}}
 task:=FollowupTask{Device:id,Status:"task_available",TaskID:id,Stage:"awaiting_reassessment",Revision:3,LastActivity:at,Reassessment:"signal_persists",Action:&FollowupAction{At:at,Revision:3,Outcome:"signal_persists"}}
 f:=ReviewFollowups(w,[]FollowupTask{task},n)
 f.Rows[0].EvidenceGeneration="generation-one"
 f.Rows[0].SignatureReview=&FollowupSignatureReview{Status:"later_cluster_code_observed",MatchingObservations:1}
 r:=ReviewAccountability(w,f,n).Rows[0]
 in:=AcknowledgeRequest{r.EvidenceContext,0,id,2,r.Context,"team-1"}
 next,code:=AcknowledgeEscalation(w,f,in,n)
 if code!=200||next.Acknowledgements[0].Baseline==nil{t.Fatal(next,code)}
 raw,e:=json.Marshal(next);if e!=nil{t.Fatal(e)}
 var restored ClusterWorkspace
 if json.Unmarshal(raw,&restored)!=nil||!ValidWorkspace(restored,n){t.Fatal("round trip")}
 if row:=ReviewAccountability(restored,f,n).Rows[0];row.Status!="acknowledged"||row.Delta.Status!="unchanged"||len(row.Delta.Changes)!=0{t.Fatal(row)}
 for _,tc:=range []struct{name string;change func(*FollowupRow);kind,before,after string}{
  {"new generation",func(r *FollowupRow){r.EvidenceGeneration="generation-two"},"system_snapshot","eligible","eligible_new_generation"},
  {"unavailable generation",func(r *FollowupRow){r.EvidenceGeneration=""},"system_snapshot","eligible","unavailable"},
  {"task revision",func(r *FollowupRow){r.TaskRevision=4;r.ActionReview.ActionRevision=4},"task_revision","3","4"},
  {"selected count",func(r *FollowupRow){r.SignatureReview=&FollowupSignatureReview{Status:"later_cluster_code_observed",MatchingObservations:2}},"selected_code_observation_count","1","2"},
  {"signature unavailable",func(r *FollowupRow){r.SignatureReview=&FollowupSignatureReview{Status:"later_evidence_unavailable"}},"selected_code_status","later_cluster_code_observed","later_evidence_unavailable"},
  {"signature count unavailable",func(r *FollowupRow){r.SignatureReview=&FollowupSignatureReview{Status:"later_evidence_unavailable"}},"selected_code_observation_count","1","unavailable"},
  {"rule outcome",func(r *FollowupRow){r.Reassessment="no_current_signal_unverified";r.ActionReview.Outcome=r.Reassessment;r.ActionReview.Status="no_signal_unverified"},"action_outcome","signal_persists","no_current_signal_unverified"},
 }{t.Run(tc.name,func(t *testing.T){v:=f;v.Rows=append([]FollowupRow{},f.Rows...);tc.change(&v.Rows[0]);row:=ReviewAccountability(restored,v,n).Rows[0];if row.Status!="review_changed"||row.Delta.Status!="changes_observed"||row.Delta.Code!=159{t.Fatal(row)};found:=false;for _,d:=range row.Delta.Changes{if d.Kind==tc.kind&&d.Before==tc.before&&d.After==tc.after{found=true}};if !found{t.Fatal(row.Delta)}})}
 f.Rows[0].SignatureReview.MatchingObservations=3
 if next.Acknowledgements[0].Baseline.Row.SignatureReview.MatchingObservations!=1{t.Fatal("baseline aliased")}
 f.Rows[0].SignatureReview.MatchingObservations=1
 legacy:=restored;legacy.Acknowledgements=append([]Acknowledgement{},restored.Acknowledgements...);legacy.Acknowledgements[0].Baseline=nil
 row:=ReviewAccountability(legacy,f,n).Rows[0]
 if row.Status!="acknowledged"||row.Delta.Status!="baseline_unavailable"{t.Fatal(row)}
 in.ExpectedRevision=1
 upgraded,c:=AcknowledgeEscalation(legacy,f,in,n)
 if c!=200||upgraded.Acknowledgements[1].Baseline==nil{t.Fatal(c)}
 restored.Acknowledgements[0].Baseline.Row.TaskRevision++
 if ValidWorkspace(restored,n)||ReviewAccountability(restored,f,n).Status!="invalid_context"{t.Fatal("tampered baseline accepted")}
}
