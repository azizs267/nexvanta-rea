package restartknowledge

import "sort"

const WorkspaceActionLimit = 32

type WorkspaceAction struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"requirement_kind"`
 CollectionID int `json:"collection_id,omitempty"`
 Action string `json:"action"`
 Status string `json:"status"`
 BlockedByKind string `json:"blocked_by_requirement,omitempty"`
 Check string `json:"check"`
 rank int
 gate bool
}

type WorkspaceActionPlan struct {
 Status string `json:"status"`
 Total int `json:"pending_requirements"`
 Ready int `json:"review_first"`
 Deferred int `json:"deferred_by_dependency"`
 Omitted int `json:"omitted_actions"`
 Items []WorkspaceAction `json:"items"`
 Limitation string `json:"limitation"`
}

// Actions are review suggestions, not executable jobs. Earlier gates apply
// only to the same endpoint's latest follow-up request.
func PlanReadinessActions(r InvestigationReadiness) WorkspaceActionPlan {
 return planReadinessActions(r,WorkspaceActionLimit)
}

func planReadinessActions(r InvestigationReadiness,limit int) WorkspaceActionPlan {
 invalid:=WorkspaceActionPlan{Status:"invalid_context",Items:[]WorkspaceAction{},Limitation:"Advisory review order only. Dependencies apply within one endpoint and latest request. No automatic collection, task mutation, root-cause verdict or verified recovery. Supported requirements are omitted; no pending requirements does not establish health."}
 if r.Total!=len(r.Items)||r.Pending<0||r.Supported<0||r.Total>WorkspaceReviewLimit*CollectionAdviceLimit+CollectionHistoryLimit||r.Pending+r.Supported!=r.Total{return invalid}
 switch r.Status{
 case "no_requirements_identified":if r.Total!=0{return invalid}
 case "bounded_requirements_supported":if r.Total==0||r.Pending!=0{return invalid}
 case "requirements_pending":if r.Pending==0{return invalid}
 default:return invalid
 }
 type key struct{device,kind string}
 seen:=map[key]bool{}
 revisions:=map[string]int{}
 items:=[]WorkspaceAction{}
 for _,v:=range r.Items{
  k:=key{v.Device,v.Kind}
  if !workspaceDeviceID.MatchString(v.Device)||v.RequestRevision<2||v.RequestRevision>WorkspaceReviewLimit+1||!validCollectionKind(v.Kind)||seen[k]||v.CollectionID<0||v.CollectionID>CollectionHistoryLimit{return invalid}
  if prev:=revisions[v.Device];prev!=0&&prev!=v.RequestRevision{return invalid};revisions[v.Device]=v.RequestRevision;seen[k]=true
  if v.CollectionID==0{if v.Stage!=""||!v.Recommended||v.Status!="not_requested"{return invalid}}else{
   switch v.Stage{case "requested","receipt_reported","review_reported","gap_reported":default:return invalid}
   if v.Status=="not_requested"{return invalid}
  }
  if v.Status=="supported_for_bounded_review"{continue}
  a:=WorkspaceAction{Device:v.Device,RequestRevision:v.RequestRevision,Kind:v.Kind,CollectionID:v.CollectionID,Status:"review_first",rank:3}
  switch v.Status{
  case "endpoint_unavailable":a.Action="check_endpoint_availability";a.Check="Verify authorized endpoint availability before reviewing evidence.";a.rank=0;a.gate=true
  case "association_unresolved":a.Action="resolve_association";a.Check="Reconcile original boot and numeric marker identities before interpreting observations.";a.rank=1;a.gate=true
  case "awaiting_eligible_snapshot":a.Action="review_snapshot_availability";a.Check="Review whether a fresh same-source post-request snapshot is available.";a.rank=2;a.gate=true
  case "validation_unavailable":a.Action="review_validation_gap";a.Check="Inspect the missing or inconsistent evidence projection before interpretation."
  case "selected_marker_unavailable":a.Action="review_marker_coverage";a.Check="Review bounded selected-code marker coverage; absence does not prove recovery."
  case "manual_review_required":a.Action="review_authorized_evidence";a.Check="Review the requested evidence using authorized sources; no automatic collection."
  case "not_requested":a.Action="review_collection_recommendation";a.Check="Review the current recommendation before recording a collection request."
  default:return invalid
  }
  if a.rank>1&&v.Kind=="resolve_boot_identity"{a.rank=1;a.gate=true}
  if a.rank>2&&v.Kind=="refresh_system"{a.rank=2;a.gate=true}
  items=append(items,a)
 }
 if len(items)!=r.Pending{return invalid}
 less:=func(a,b WorkspaceAction)bool{if a.rank!=b.rank{return a.rank<b.rank};if a.Device!=b.Device{return a.Device<b.Device};return a.Kind<b.Kind}
 sort.Slice(items,func(i,j int)bool{return less(items[i],items[j])})
 gates:=map[string]WorkspaceAction{}
 for _,a:=range items{if _,ok:=gates[a.Device];!ok&&a.gate{gates[a.Device]=a}}
 out:=invalid;out.Status="no_pending_requirements";out.Total=len(items)
 for i:=range items{
  a:=&items[i]
  if g,ok:=gates[a.Device];ok&&g.rank<a.rank{a.Status="deferred";a.BlockedByKind=g.Kind;out.Deferred++}else{out.Ready++}
 }
 sort.Slice(items,func(i,j int)bool{a,b:=items[i],items[j];if a.Status!=b.Status{return a.Status=="review_first"};return less(a,b)})
 if out.Total>0{out.Status="review_available"}
 if len(items)>limit{out.Omitted=len(items)-limit;items=items[:limit]}
 out.Items=items
 return out
}
