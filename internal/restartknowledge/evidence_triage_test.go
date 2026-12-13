package restartknowledge

import "testing"

func TestEvidenceTriage(t *testing.T){
 for _,tc:=range []struct{name string;changes []EvidenceDeltaItem;primary string;categories int}{
  {"refresh",[]EvidenceDeltaItem{{"system_snapshot","eligible","eligible_new_generation"}},"snapshot_refresh",1},
  {"loss",[]EvidenceDeltaItem{{"system_snapshot","eligible","unavailable"}},"evidence_degradation",1},
  {"restored",[]EvidenceDeltaItem{{"system_snapshot","unavailable","eligible"}},"evidence_availability_change",1},
  {"count increase",[]EvidenceDeltaItem{{"selected_code_observation_count","1","2"}},"selected_code_count_increased",2},
  {"count decrease",[]EvidenceDeltaItem{{"selected_code_observation_count","2","1"}},"signature_observation_change",1},
  {"mixed",[]EvidenceDeltaItem{{"selected_code_observation_count","1","2"},{"system_snapshot","eligible","unavailable"},{"task_revision","3","4"}},"evidence_degradation",4},
  {"persistent",[]EvidenceDeltaItem{{"action_outcome","no_current_signal_unverified","signal_persists"}},"persistent_rule_observation",2},
  {"maintenance",[]EvidenceDeltaItem{{"task_revision","3","4"}},"maintenance_context_change",1},
  {"request",[]EvidenceDeltaItem{{"request_revision","2","3"}},"request_change",1},
  {"duplicate",[]EvidenceDeltaItem{{"task_revision","3","4"},{"task_revision","4","5"}},"manual_review",0},
  {"bad count",[]EvidenceDeltaItem{{"selected_code_observation_count","1","33"}},"manual_review",0},
  {"unknown",[]EvidenceDeltaItem{{"unknown","a","b"}},"manual_review",0},
 }{t.Run(tc.name,func(t *testing.T){r:=TriageEvidenceDelta(EvidenceDelta{Status:"changes_observed",Code:159,Changes:tc.changes});if r.Primary!=tc.primary||len(r.Categories)!=tc.categories||r.Check==""{t.Fatal(r)}})}
 for _,status:=range []string{"baseline_unavailable","other_projection_change","unchanged"}{if r:=TriageEvidenceDelta(EvidenceDelta{Status:status,Code:159});r.Status!=status||len(r.Categories)!=0{t.Fatal(r)}}
}
