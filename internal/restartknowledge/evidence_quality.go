package restartknowledge

// EvidenceQuality describes reference completeness, never causal confidence.
type EvidenceQuality struct {
 Class string `json:"class"`
 Reason string `json:"reason"`
 MissingMarkerTimes int `json:"missing_marker_times"`
}

// ClassifyEvidence checks the displayed reference set. It does not validate
// the original events, prove independent failures, or infer missing times.
func ClassifyEvidence(g PlanEvidenceGroup) EvidenceQuality {
 out:=EvidenceQuality{Class:"unavailable",Reason:"No valid retained reference set is available."}
 checked:=BoundPlanEvidence(g.Kind,g.Refs)
 if g.Status=="invalid_evidence"||checked.Status=="invalid_evidence"||checked.Total!=len(g.Refs)||g.Total<len(g.Refs)||len(g.Refs)>PlanEvidenceLimit||g.Truncated!=(g.Total>len(g.Refs)){return out}
 if g.Status=="no_retained_reference"&&g.Total==0{return out}
 if g.Status!="references_available"||len(g.Refs)==0{return out}
 sections:=map[string]int{}
 cpu,ram,appBoot,appRecord:=map[uint64]bool{},map[uint64]bool{},map[uint64]bool{},map[uint64]bool{}
 for _,r:=range checked.Refs{
  sections[r.Section]++
  switch r.Section{
  case "system_marker":if r.At==nil{out.MissingMarkerTimes++}
  case "cpu_run":cpu[r.BootRecord]=true
  case "ram_run":ram[r.BootRecord]=true
  case "application_marker":appBoot[r.BootRecord]=true;appRecord[r.Record]=true
  }
 }
 switch g.Kind{
 case "resolve_association","resolve_record_identity":out.Class="unresolved_identity";out.Reason="References identify an association or identity problem, not established failure evidence.";return out
 case "obtain_missing_evidence":out.Class="coverage_gap";out.Reason="The check identifies missing or limited evidence, not a supporting failure observation.";return out
 }
 if g.Truncated{out.Class="display_limited";out.Reason="Additional references were omitted; the displayed set cannot establish reference completeness.";return out}
 sufficient:=false
 switch g.Kind{
 case "inspect_crash_evidence","inspect_unclean_shutdown","verify_restart_intent":sufficient=sections["boot_observation"]>0&&sections["system_marker"]>0
 case "compare_failure_evidence":sufficient=sections["maintenance_action"]>0&&sections["boot_observation"]>0&&sections["system_marker"]>0
 case "compare_resource_context":sufficient=len(cpu)>=2||len(ram)>=2
 case "compare_application_context":sufficient=len(appBoot)>=2&&len(appRecord)>=2
 }
 if !sufficient{out.Class="incomplete_reference_set";out.Reason="Required reference categories or distinct observation identities are missing.";return out}
 if out.MissingMarkerTimes>0{out.Class="partially_timed_references";out.Reason="Required reference categories are present, but some System marker times are unavailable.";return out}
 out.Class="reference_set_present";out.Reason="Required displayed reference categories and timestamps are present; underlying coverage and causality remain unverified."
 return out
}
