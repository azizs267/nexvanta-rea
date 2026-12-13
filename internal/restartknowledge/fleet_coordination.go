package restartknowledge

import (
 "sort"
 "time"
)

const CoordinationDisplayLimit = 20

type CoordinationReference struct {
 Code uint32 `json:"code"`
 RequestRevision int `json:"request_revision"`
 CollectionID int `json:"collection_id,omitempty"`
}
type CoordinationGroup struct {
 Source string `json:"source_class"`
 Device string `json:"device_id"`
 Action string `json:"action"`
 References []CoordinationReference `json:"workspace_references"`
}
type FleetCoordination struct {
 Status string `json:"status"`
 Pending int `json:"pending_actions"`
 Ready int `json:"review_first"`
 Deferred int `json:"deferred"`
 SharedGroups int `json:"shared_review_groups"`
 SharedActions int `json:"actions_in_shared_groups"`
 Omitted int `json:"omitted_groups"`
 Groups []CoordinationGroup `json:"groups"`
 Limitation string `json:"limitation"`
}

func EmptyFleetCoordination(status string) FleetCoordination {
 return FleetCoordination{Status:status,Groups:[]CoordinationGroup{},Limitation:"Advisory coordination of review-first System refresh actions only, for the same endpoint and source across distinct stop-code workspaces. Each request and receipt remains independent. No shared completion, automatic collection, cross-source grouping, or proven workload savings. Counts include actions outside workspace display limits."}
}

func CoordinateFleetInvestigations(inputs []ReadinessInput,now time.Time) FleetCoordination {
 invalid:=EmptyFleetCoordination("invalid_workspace_context")
 if now.IsZero()||len(inputs)>WorkspaceLimit{return invalid}
 outcomes:=[]OutcomeInput{}
 for _,in:=range inputs{outcomes=append(outcomes,in.OutcomeInput)}
 summary:=SummarizeFleetOutcomes(outcomes,now)
 if summary.Status!="review_available"&&summary.Status!="no_followup_requests"{return invalid}
 out:=EmptyFleetCoordination("no_shared_review_groups")
 type key struct{source,device,action string}
 groups:=map[key][]CoordinationReference{}
 for _,in:=range inputs{
  w:=in.Workspace
  r:=ReviewInvestigationReadiness(w,in.Followups,in.Tracking,now)
  p:=planReadinessActions(r,WorkspaceReviewLimit*CollectionAdviceLimit+CollectionHistoryLimit)
  if p.Status=="invalid_context"||p.Omitted!=0||p.Total!=r.Pending{return invalid}
  out.Pending+=p.Total;out.Ready+=p.Ready;out.Deferred+=p.Deferred
  for _,a:=range p.Items{
   if a.Status!="review_first"||a.Kind!="refresh_system"||(a.Action!="review_collection_recommendation"&&a.Action!="review_snapshot_availability"){continue}
   k:=key{w.Source,a.Device,a.Action}
   groups[k]=append(groups[k],CoordinationReference{w.Code,a.RequestRevision,a.CollectionID})
  }
 }
 for k,refs:=range groups{
  if len(refs)<2{continue}
  sort.Slice(refs,func(i,j int)bool{return refs[i].Code<refs[j].Code})
  out.SharedActions+=len(refs)
  out.Groups=append(out.Groups,CoordinationGroup{k.source,k.device,k.action,refs})
 }
 sort.Slice(out.Groups,func(i,j int)bool{a,b:=out.Groups[i],out.Groups[j];if len(a.References)!=len(b.References){return len(a.References)>len(b.References)};if a.Source!=b.Source{return a.Source<b.Source};if a.Device!=b.Device{return a.Device<b.Device};return a.Action<b.Action})
 out.SharedGroups=len(out.Groups)
 if out.SharedGroups>0{out.Status="shared_review_available"}
 if out.SharedGroups>CoordinationDisplayLimit{out.Omitted=out.SharedGroups-CoordinationDisplayLimit;out.Groups=out.Groups[:CoordinationDisplayLimit]}
 return out
}
