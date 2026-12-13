package restartknowledge

import "time"

// ConfirmationCollection is an internal projection of the latest exact
// endpoint/request/kind readiness row, not an operator-submitted claim.
type ConfirmationCollection struct {
 Kind, Status, Stage string
 ID int
 CollectedAt, ReceivedAt *time.Time
 Code uint32
 MatchingBoots int
 ValidationStatus string
}
type HypothesisConfirmationCheck struct {
 Kind string `json:"kind"`
 CollectionKind string `json:"collection_kind,omitempty"`
 Status string `json:"status"`
 CollectionID int `json:"collection_id,omitempty"`
 ReportedStage string `json:"reported_stage,omitempty"`
 ReadinessStatus string `json:"readiness_status,omitempty"`
 Check string `json:"check"`
}
type HypothesisConfirmationRow struct {
 Kind string `json:"hypothesis_kind"`
 BootRecords []uint64 `json:"boot_records"`
 ActionRevision int `json:"action_revision,omitempty"`
 Checks []HypothesisConfirmationCheck `json:"checks"`
}
type HypothesisConfirmationReport struct {
 Status string `json:"status"`
 Source string `json:"source_class"`
 Code uint32 `json:"selected_code"`
 OmittedHypotheses int `json:"omitted_hypotheses"`
 Checks int `json:"confirmation_checks"`
 BoundedContext int `json:"checks_with_matching_bounded_context"`
 Rows []HypothesisConfirmationRow `json:"rows"`
 NextCheck string `json:"next_check"`
 Limitation string `json:"limitation"`
}

// ReviewHypothesisConfirmation never treats a reported collection stage or
// a fresh snapshot as confirmation of an explanation. Checks may overlap.
func ReviewHypothesisConfirmation(e SelectedHypothesisEvidence, collections []ConfirmationCollection, now time.Time) HypothesisConfirmationReport {
 invalid:=HypothesisConfirmationReport{Status:"invalid_context",Source:e.Source,Code:e.Code,Rows:[]HypothesisConfirmationRow{},NextCheck:"Reconcile diagnostic evidence and collection context.",Limitation:"Advisory confirmation checks only; every check requires authorized review. Matching System receipts support bounded context, not original failure onset, inspection or cause. Reported collection stages are not proof. Unlisted collection kinds are not automatically requested. Check counts may overlap across hypotheses. No automatic collection or closure."}
 if now.IsZero()||e.Code==0||(e.Source!="native"&&e.Source!="synthetic")||len(collections)>12{return invalid}
 byKind:=map[string]ConfirmationCollection{};ids:=map[int]bool{}
 for _,c:=range collections{
  switch c.Kind{case "resolve_boot_identity","refresh_system","resolve_history_identity","review_report_limits","system_marker_time","maintenance_baseline","resource_coverage","application_coverage","reference_gap","crash_metadata","power_thermal","restart_intent":default:return invalid}
  if _,ok:=byKind[c.Kind];ok{return invalid}
  if c.ID<0||c.ID>192||c.ID>0&&ids[c.ID]{return invalid}
  if c.ID==0{if c.Status!="not_requested"||c.Stage!=""{return invalid}}else{
   ids[c.ID]=true
   switch c.Stage{case "requested","receipt_reported","review_reported","gap_reported":default:return invalid}
   switch c.Status{case "endpoint_unavailable","manual_review_required","awaiting_eligible_snapshot","validation_unavailable","association_unresolved","selected_marker_unavailable","supported_for_bounded_review":default:return invalid}
  }
  byKind[c.Kind]=c
 }
 out:=invalid
 switch e.Status{
 case "endpoint_unavailable","eligible_same_source_snapshot_unavailable","association_or_coverage_unavailable":
  if len(e.Boots)!=0||e.Hypotheses!=nil{return invalid};out.Status="evidence_context_unavailable";out.NextCheck="Review endpoint availability, same-source System coverage and boot identity before hypothesis confirmation.";return out
 case "selected_code_not_observed_unverified","selected_code_references_available":
 default:return invalid
 }
 if e.CollectedAt==nil||e.ReceivedAt==nil||e.CollectedAt.IsZero()||e.ReceivedAt.Before(*e.CollectedAt)||e.ReceivedAt.After(now)||now.Sub(*e.CollectedAt)>15*time.Minute||e.Hypotheses==nil||len(e.Boots)>100{return invalid}
 h:=e.Hypotheses
 if h.Source!=e.Source||len(h.Items)>ContextHypothesisLimit||h.Omitted<0||h.Total!=len(h.Items)+h.Omitted||(h.Total==0&&h.Status!="no_context_hypotheses")||(h.Total>0&&h.Status!="review_available"){return invalid}
 if e.Status=="selected_code_not_observed_unverified"{
  if len(e.Boots)!=0||h.Total!=0{return invalid};out.Status="selected_code_not_observed_unverified";out.NextCheck="Review bounded selected-code coverage; missing observations do not establish recovery.";return out
 }
 if len(e.Boots)==0{return invalid}
 bootIDs:=map[uint64]bool{};all:=[]uint64{};updates:=[]uint64{}
 for _,b:=range e.Boots{if b.BootRecord==0||bootIDs[b.BootRecord]||len(b.Markers)==0{return invalid};bootIDs[b.BootRecord]=true;all=append(all,b.BootRecord);if b.Update!=nil{updates=append(updates,b.BootRecord)}}
 check:=func(kind,collection,description string) HypothesisConfirmationCheck{
  v:=HypothesisConfirmationCheck{Kind:kind,CollectionKind:collection,Status:"manual_confirmation_required",Check:description}
  if collection==""{return v}
  c,ok:=byKind[collection];if !ok{v.Status="no_current_collection_requirement";return v}
  v.CollectionID=c.ID;v.ReportedStage=c.Stage;v.ReadinessStatus=c.Status
  v.Status="confirmation_evidence_pending"
  if c.Status=="supported_for_bounded_review"{
   if (collection=="system_marker_time"||collection=="refresh_system")&&c.CollectedAt!=nil&&c.ReceivedAt!=nil&&c.CollectedAt.Equal(*e.CollectedAt)&&c.ReceivedAt.Equal(*e.ReceivedAt)&&c.Code==e.Code&&c.MatchingBoots==len(e.Boots)&&c.ValidationStatus=="selected_code_references_available"{v.Status="bounded_context_available_confirmation_pending"}else{v.Status="receipt_context_not_matched"}
  }
  return v
 }
 marker:=func()HypothesisConfirmationCheck{return check("original_marker_timing","system_marker_time","Review original marker timestamps and independent failure onset; boot time is not failure onset.")}
 dump:=func()HypothesisConfirmationCheck{return check("authorized_dump_analysis","crash_metadata","Review authorized dump parameters, stack and component identity; never infer the failing component from a numeric code alone.")}
 add:=func(kind string,records []uint64,rev int,checks ...HypothesisConfirmationCheck){
  out.Rows=append(out.Rows,HypothesisConfirmationRow{kind,append([]uint64{},records...),rev,checks});out.Checks+=len(checks)
  for _,c:=range checks{if c.Status=="bounded_context_available_confirmation_pending"{out.BoundedContext++}}
 }
 add("selected_code_marker_review",all,0,marker(),dump())
 seen:=map[struct{kind string;rev int}]bool{}
 for _,v:=range h.Items{
  key:=struct{kind string;rev int}{v.Kind,v.ActionRevision}
  if seen[key]||v.Code!=e.Code||len(v.BootRecords)==0{return invalid};seen[key]=true
  refs:=map[uint64]bool{};for _,id:=range v.BootRecords{if !bootIDs[id]||refs[id]{return invalid};refs[id]=true}
  if v.Kind=="same_code_after_reported_maintenance"{if v.ActionRevision<3||v.ActionRevision>32{return invalid}}else if v.ActionRevision!=0||len(refs)<2{return invalid}
  switch v.Kind{
  case "recurring_numeric_signature":add(v.Kind,v.BootRecords,0,marker(),dump())
  case "prior_sustained_cpu":add(v.Kind,v.BootRecords,0,marker(),check("cpu_pressure_attribution","resource_coverage","Review sustained CPU samples, cadence gaps, workload attribution and actual failure onset."))
  case "prior_sustained_ram":add(v.Kind,v.BootRecords,0,marker(),check("memory_pressure_attribution","resource_coverage","Review sustained RAM samples, commit usage and actual failure onset."))
  case "prior_application_marker":add(v.Kind,v.BootRecords,0,marker(),check("application_signature_identity","application_coverage","Review original Application markers, exact signatures and application/module versions."))
  case "same_code_after_reported_maintenance":add(v.Kind,v.BootRecords,v.ActionRevision,marker(),check("maintenance_baseline_review","maintenance_baseline","Review recorded action baseline, actual authorized maintenance and later eligible observations."),dump())
  default:return invalid
  }
 }
 if len(updates)>0{add("prior_update_context_review",updates,0,marker(),check("verified_update_identity","","Verify installed update identity and compare earlier same-code observations; a prior update marker alone does not establish regression."))}
 out.Status="additional_confirmation_required";out.OmittedHypotheses=h.Omitted;out.NextCheck="Review the listed confirmation gaps; no hypothesis is independently confirmed by this report."
 return out
}
