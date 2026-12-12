package restartknowledge

// CollectionAdvice describes a request for authorized evidence, never a job.
type CollectionAdvice struct {
 Kind string `json:"kind"`
 Category string `json:"category"`
 Request string `json:"request"`
}
type CollectionAdvisor struct {
 Status string `json:"status"`
 Total int `json:"total"`
 Truncated bool `json:"truncated"`
 Items []CollectionAdvice `json:"items"`
 Limitation string `json:"limitation"`
}

const CollectionAdviceLimit = 8

// AdviseCollection accepts fixed gap categories only. Unresolved boot identity
// and unavailable system evidence gate more specific requests.
func AdviseCollection(kinds []string) CollectionAdvisor {
 out:=CollectionAdvisor{Status:"invalid_input",Items:[]CollectionAdvice{},Limitation:"Requests for authorized review only. No collection, remote commands, memory dumps, or remediation are initiated. Additional context is not proof of cause or repair."}
 if len(kinds)>64{return out}
 catalog:=[]CollectionAdvice{
  {"resolve_boot_identity","association","Review original System event identities and boot boundaries before collecting evidence for a particular failure."},
  {"refresh_system","coverage","Obtain a fresh, bounded, authorized System event snapshot with retention and truncation information."},
  {"resolve_history_identity","association","Verify retained System log identity and action baseline identity before comparing historical observations."},
  {"review_report_limits","coverage","Review omitted or truncated report sections using existing authorized evidence; do not assume omitted records are absent."},
  {"system_marker_time","coverage","Review original System marker timestamps and clock context; do not substitute the boot timestamp."},
  {"maintenance_baseline","coverage","Review audited maintenance baseline and eligible post-action observation coverage; never reconstruct an unrecorded action from current telemetry."},
  {"resource_coverage","coverage","Review fresh same-source CPU and RAM samples and cadence gaps around boot observations; older missing samples may not be recoverable."},
  {"application_coverage","coverage","Review same-source bounded Application log coverage and original crash marker timestamps."},
  {"reference_gap","coverage","Review the original authorized report for missing or invalid supporting references before interpreting the finding."},
  {"crash_metadata","supplementary","Review authorized crash dump metadata, reported stop code, driver versions and approved analysis results; do not transmit dump contents automatically."},
  {"power_thermal","supplementary","Review available UPS, power and thermal observations using approved sources; these sensors may not be collected by the agent."},
  {"restart_intent","supplementary","Compare restart intent markers with approved maintenance and restart completion records."},
 }
 allowed:=map[string]bool{};for _,c:=range catalog{allowed[c.Kind]=true}
 seen:=map[string]bool{}
 for _,k:=range kinds{if !allowed[k]{return out};seen[k]=true}
 for _,c:=range catalog{
  if !seen[c.Kind]{continue}
  if seen["resolve_boot_identity"]&&c.Kind!="resolve_boot_identity"{continue}
  if !seen["resolve_boot_identity"]&&seen["refresh_system"]&&c.Kind!="refresh_system"{continue}
  out.Items=append(out.Items,c)
 }
 out.Total=len(out.Items);out.Status="review_available"
 if seen["resolve_boot_identity"]{out.Status="association_unresolved"}else if seen["refresh_system"]{out.Status="system_evidence_unavailable"}else if out.Total==0{out.Status="no_additional_requests"}
 if out.Total>CollectionAdviceLimit{out.Truncated=true;out.Items=out.Items[:CollectionAdviceLimit]}
 return out
}
