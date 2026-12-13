package restartknowledge

import (
 "strings"
 "testing"
)

func TestAdviseCollection(t *testing.T){
 for _,tc:=range []struct{name string;kinds []string;status string;want []string}{
  {"none",nil,"no_additional_requests",nil},
  {"association gate",[]string{"resource_coverage","resolve_boot_identity","crash_metadata"},"association_unresolved",[]string{"resolve_boot_identity"}},
  {"system gate",[]string{"resource_coverage","refresh_system","crash_metadata"},"system_evidence_unavailable",[]string{"refresh_system"}},
  {"both gates",[]string{"refresh_system","resolve_boot_identity"},"association_unresolved",[]string{"resolve_boot_identity"}},
  {"ordered dedup",[]string{"crash_metadata","system_marker_time","resource_coverage","system_marker_time","maintenance_baseline"},"review_available",[]string{"system_marker_time","maintenance_baseline","resource_coverage","crash_metadata"}},
  {"invalid",[]string{"private payload"},"invalid_input",nil},
  {"invalid before gate",[]string{"resolve_boot_identity","private payload"},"invalid_input",nil},
  {"oversized",make([]string,65),"invalid_input",nil},
  {"supplementary",[]string{"power_thermal","restart_intent"},"review_available",[]string{"power_thermal","restart_intent"}},
 }{t.Run(tc.name,func(t *testing.T){v:=AdviseCollection(tc.kinds);if v.Status!=tc.status||v.Total!=len(tc.want)||len(v.Items)!=len(tc.want)||v.Items==nil||v.Truncated{t.Fatal(v)};for i,k:=range tc.want{if v.Items[i].Kind!=k||v.Items[i].Request==""||strings.Contains(v.Items[i].Request,"private payload"){t.Fatal(v)}};if tc.name=="supplementary"&&v.Items[0].Category!="supplementary"{t.Fatal(v)}})}
}

func TestCollectionAdviceLimit(t *testing.T){
 kinds:=[]string{"restart_intent","power_thermal","crash_metadata","reference_gap","application_coverage","resource_coverage","maintenance_baseline","system_marker_time","review_report_limits","resolve_history_identity"}
 v:=AdviseCollection(kinds)
 if v.Total!=10||!v.Truncated||len(v.Items)!=8||v.Items[0].Kind!="resolve_history_identity"||v.Items[7].Kind!="crash_metadata"||kinds[0]!="restart_intent"{t.Fatal(v)}
}
