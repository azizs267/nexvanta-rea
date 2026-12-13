package restartknowledge

import "testing"

func TestCompareFollowupSignature(t *testing.T){
 baseline:=[]Signature{{159,1,[]uint64{2}},{292,3,[]uint64{4}}}
 matching:=[]Signature{{159,5,[]uint64{6}},{159,7,[]uint64{8}},{292,9,[]uint64{10}}}
 for _,tc:=range []struct{name string;code uint32;base,current []Signature;eligible bool;status string;count int}{
  {"selected code only",159,baseline,matching,true,"later_cluster_code_observed",2},
  {"other baseline code",159,baseline,matching[2:],true,"no_cluster_code_observed_unverified",0},
  {"empty current",159,baseline,nil,true,"no_cluster_code_observed_unverified",0},
  {"missing baseline",159,nil,matching,true,"baseline_unavailable",0},
  {"wrong baseline code",26,baseline,matching,true,"cluster_code_not_in_baseline",0},
  {"ineligible",159,baseline,matching,false,"later_evidence_unavailable",0},
  {"overlap other code",159,baseline,[]Signature{{159,5,[]uint64{6}},{292,3,[]uint64{10}}},true,"record_identity_overlap_unresolved",0},
  {"overlap marker",159,baseline,[]Signature{{159,5,[]uint64{4}}},true,"record_identity_overlap_unresolved",0},
  {"invalid current",159,baseline,[]Signature{{159,5,nil}},true,"invalid_signature_context",0},
  {"invalid baseline",159,[]Signature{{159,1,nil}},matching,true,"invalid_signature_context",0},
  {"zero code",0,baseline,matching,true,"invalid_signature_context",0},
 }{t.Run(tc.name,func(t *testing.T){r:=CompareFollowupSignature(tc.code,tc.base,tc.current,tc.eligible);if r.Status!=tc.status||r.MatchingObservations!=tc.count||r.Check==""{t.Fatal(r)}})}
}
