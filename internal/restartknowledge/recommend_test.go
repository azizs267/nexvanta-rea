package restartknowledge

import "testing"

func TestRecommend(t *testing.T) {
	match := Signature{159,10,[]uint64{11}}
	a := []Attempt{{1,"no_current_signal_unverified","later_same_numeric_code_observed",[]Signature{match}},{2,"signal_persists","record_identity_overlap_unresolved",nil},{3,"evidence_unavailable","baseline_unavailable",nil},{4,"signal_persists","no_matching_observation_unverified",nil}}
	r := Recommend("retained_rule_history",a)
	if r.Status != "review_available" || r.Total != 3 || len(r.Checks)!=3 || r.Checks[0].Kind!="resolve_record_identity" || r.Checks[1].ActionRevision!=1 || r.Checks[1].Kind!="compare_failure_evidence" || r.Checks[2].Kind!="obtain_missing_evidence" { t.Fatal(r) }
	r.Checks[1].Matches[0].EvidenceRecords[0]=99
	if a[0].Matches[0].EvidenceRecords[0]!=11 { t.Fatal("input mutated") }
	if r=Recommend("history_invalid",a);r.Status!="history_unavailable"||len(r.Checks)!=0 { t.Fatal(r) }
	for _, bad := range [][]Attempt{
		{{1,"verified_fix","baseline_unavailable",nil}},
		{{1,"signal_persists","later_same_numeric_code_observed",nil}},
		{{1,"signal_persists","baseline_unavailable",[]Signature{match}}},
		{{1,"signal_persists","baseline_unavailable",nil},{1,"signal_persists","baseline_unavailable",nil}},
		{{33,"signal_persists","baseline_unavailable",nil}},
	} { if r=Recommend("retained_rule_history",bad);r.Status!="invalid_input"||len(r.Checks)!=0 {t.Fatal(r)} }
	if r=Recommend("retained_rule_history",a[3:]);r.Status!="no_additional_checks"||r.Total!=0 { t.Fatal(r) }
}

func TestRecommendLimit(t *testing.T) {
	a:=[]Attempt{}
	for i:=1;i<=10;i++ {a=append(a,Attempt{i,"signal_persists","baseline_unavailable",nil})}
	r:=Recommend("retained_rule_history",a)
	if !r.Truncated||r.Total!=10||len(r.Checks)!=RecommendationLimit||r.Checks[0].ActionRevision!=10||r.Checks[7].ActionRevision!=3 {t.Fatal(r)}
}
