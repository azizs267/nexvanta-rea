package restartknowledge

import (
 "reflect"
 "testing"
 "time"
)

func TestFollowupCollection(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001";req:=n.Add(-time.Hour);at:=n.Add(-time.Minute)
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:req,Revision:2,Reviews:[]WorkspaceReview{{2,req,id,"follow_up_requested"}}}
 task:=FollowupTask{Device:id,Status:"task_available",TaskID:id,Stage:"awaiting_reassessment",Revision:3,LastActivity:at,Reassessment:"signal_persists",Action:&FollowupAction{At:at,Revision:3,Outcome:"signal_persists"}}
 base:=ReviewFollowups(w,[]FollowupTask{task},n).Rows[0];base.EvidenceGeneration="generation-one"
 noTask:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n).Rows[0];noTask.EvidenceGeneration="generation-one"
 disabled:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"device_unavailable"}},n).Rows[0]
 badHistory:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"history_invalid"}},n).Rows[0];badHistory.EvidenceGeneration="generation-one"
 for _,tc:=range []struct{name string;row FollowupRow;sig *FollowupSignatureReview;missing bool;delta *EvidenceDelta;status string;kinds []string}{
  {"persistent matching",base,&FollowupSignatureReview{Status:"later_cluster_code_observed",MatchingObservations:1},false,nil,"review_available",[]string{"system_marker_time","maintenance_baseline","crash_metadata"}},
  {"identity conflict",base,&FollowupSignatureReview{Status:"record_identity_overlap_unresolved"},false,nil,"association_unresolved",[]string{"resolve_boot_identity"}},
  {"system missing",base,&FollowupSignatureReview{Status:"baseline_unavailable"},true,nil,"system_evidence_unavailable",[]string{"refresh_system"}},
  {"identity gate first",base,&FollowupSignatureReview{Status:"record_identity_overlap_unresolved"},true,nil,"association_unresolved",[]string{"resolve_boot_identity"}},
  {"missing baseline",base,&FollowupSignatureReview{Status:"baseline_unavailable"},false,nil,"review_available",[]string{"system_marker_time","maintenance_baseline"}},
  {"quiet signature",base,&FollowupSignatureReview{Status:"no_cluster_code_observed_unverified"},false,nil,"review_available",[]string{"review_report_limits","system_marker_time","maintenance_baseline"}},
  {"missing signature",base,nil,false,nil,"review_available",[]string{"system_marker_time","maintenance_baseline","reference_gap"}},
  {"unavailable endpoint",disabled,nil,true,nil,"endpoint_unavailable",[]string{}},
  {"invalid history",badHistory,nil,false,nil,"review_available",[]string{"resolve_history_identity"}},
  {"refresh only",noTask,nil,false,&EvidenceDelta{Status:"changes_observed",Code:159,Changes:[]EvidenceDeltaItem{{"system_snapshot","eligible","eligible_new_generation"}}},"no_additional_requests",[]string{}},
  {"unknown change",noTask,nil,false,&EvidenceDelta{Status:"other_projection_change",Code:159},"review_available",[]string{"reference_gap"}},
  {"invalid delta",noTask,nil,false,&EvidenceDelta{Status:"bad",Code:159},"invalid_input",[]string{}},
  {"invalid signature count",base,&FollowupSignatureReview{Status:"later_cluster_code_observed"},false,nil,"invalid_input",[]string{}},
 }{t.Run(tc.name,func(t *testing.T){r:=tc.row;r.SignatureReview=tc.sig;if tc.missing{r.EvidenceGeneration=""};v:=AdviseFollowupCollection(r,tc.delta);kinds:=[]string{};for _,a:=range v.Items{kinds=append(kinds,a.Kind)};if v.Status!=tc.status||v.Total!=len(kinds)||!reflect.DeepEqual(kinds,tc.kinds){t.Fatal(v)}})}
}
