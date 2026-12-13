package restartknowledge

import "testing"

func TestSignatureDeltaObservation(t *testing.T){
 baseline:=[]Signature{{159,1,[]uint64{11}}}
 for _,tc:=range []struct{name string;review *FollowupSignatureReview;status,count string}{
  {"missing",nil,"not_available","unavailable"},
  {"no baseline",&FollowupSignatureReview{Status:"baseline_unavailable"},"baseline_unavailable","unavailable"},
  {"unavailable later",ptrSignatureReview(CompareFollowupSignature(159,baseline,nil,false)),"later_evidence_unavailable","unavailable"},
  {"overlap",ptrSignatureReview(CompareFollowupSignature(159,baseline,baseline,true)),"record_identity_overlap_unresolved","unavailable"},
  {"eligible zero",ptrSignatureReview(CompareFollowupSignature(159,baseline,nil,true)),"no_cluster_code_observed_unverified","0"},
  {"eligible positive",ptrSignatureReview(CompareFollowupSignature(159,baseline,[]Signature{{159,2,[]uint64{12}}},true)),"later_cluster_code_observed","1"},
  {"invalid positive",&FollowupSignatureReview{Status:"later_cluster_code_observed",MatchingObservations:33},"later_cluster_code_observed","unavailable"},
  {"invalid absence",&FollowupSignatureReview{Status:"no_cluster_code_observed_unverified",MatchingObservations:1},"no_cluster_code_observed_unverified","unavailable"},
 }{t.Run(tc.name,func(t *testing.T){s,c:=signatureDeltaObservation(tc.review);if s!=tc.status||c!=tc.count{t.Fatal(s,c)}})}
}
func ptrSignatureReview(r FollowupSignatureReview)*FollowupSignatureReview{return &r}

func TestEvidenceTriageComparableCounts(t *testing.T){
 increase:=EvidenceDeltaItem{"selected_code_observation_count","0","2"}
 for _,tc:=range []struct{name string;changes []EvidenceDeltaItem;wantIncrease,availability bool}{
  {"eligible zero to positive",[]EvidenceDeltaItem{increase,{"selected_code_status","no_cluster_code_observed_unverified","later_cluster_code_observed"}},true,false},
  {"newly eligible",[]EvidenceDeltaItem{{"selected_code_observation_count","unavailable","2"},{"selected_code_status","later_evidence_unavailable","later_cluster_code_observed"}},false,true},
  {"legacy unavailable zero",[]EvidenceDeltaItem{increase,{"selected_code_status","baseline_unavailable","later_cluster_code_observed"}},false,true},
  {"new request",[]EvidenceDeltaItem{increase,{"request_revision","2","3"}},false,false},
  {"new task",[]EvidenceDeltaItem{increase,{"task_identity","a","b"}},false,false},
  {"new action",[]EvidenceDeltaItem{increase,{"action_revision","3","4"}},false,false},
  {"new observation boundary",[]EvidenceDeltaItem{increase,{"review_time","a","b"}},false,false},
  {"unchanged boundary refresh",[]EvidenceDeltaItem{increase,{"system_snapshot","eligible","eligible_new_generation"}},true,false},
 }{t.Run(tc.name,func(t *testing.T){r:=TriageEvidenceDelta(EvidenceDelta{Status:"changes_observed",Code:159,Changes:tc.changes});flags:=map[string]bool{};for _,v:=range r.Categories{flags[v]=true};if r.Status!="review_available"||flags["selected_code_count_increased"]!=tc.wantIncrease||flags["evidence_availability_change"]!=tc.availability{t.Fatal(r)}})}
}
