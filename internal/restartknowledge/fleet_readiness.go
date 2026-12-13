package restartknowledge

import (
 "sort"
 "time"
)

type ReadinessInput struct {
 OutcomeInput
 Tracking CollectionTracking
}
type ReadinessCounts struct {
 Total int `json:"requirements"`
 Supported int `json:"supported_for_bounded_review"`
 Pending int `json:"pending_requirements"`
 NotRequested int `json:"not_requested"`
 AwaitingSnapshot int `json:"awaiting_eligible_snapshot"`
 AssociationGap int `json:"association_unresolved"`
 MarkerUnavailable int `json:"selected_marker_unavailable"`
 ManualReview int `json:"manual_review_required"`
 EndpointUnavailable int `json:"endpoint_unavailable"`
 ValidationUnavailable int `json:"validation_unavailable"`
 ReportedGap int `json:"reported_gap_requirements"`
}
type FleetReadinessWorkspace struct {
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 ReadinessCounts
}
type FleetReadinessSource struct {
 Source string `json:"source_class"`
 DistinctPendingDevices int `json:"distinct_pending_devices"`
 ReadinessCounts
}
type FleetReadinessReport struct {
 Status string `json:"status"`
 DistinctPendingDevices int `json:"distinct_pending_devices"`
 Sources []FleetReadinessSource `json:"sources"`
 Workspaces []FleetReadinessWorkspace `json:"workspaces"`
 Limitation string `json:"limitation"`
}

func EmptyFleetReadiness(status string) FleetReadinessReport {
 return FleetReadinessReport{Status:status,Sources:[]FleetReadinessSource{},Workspaces:[]FleetReadinessWorkspace{},Limitation:"Bounded current-request evidence requirements, not a root-cause or repair readiness verdict. Counts are workspace-endpoint-kind combinations; endpoints may overlap. Pending device counts are deduplicated separately. Reported gaps are independent of current evidence availability. No requirements identified does not mean healthy. No automatic collection or closure."}
}

func countReadiness(c *ReadinessCounts,r ReadinessRequirement) bool {
 c.Total++
 if r.Stage=="gap_reported"{c.ReportedGap++}
 switch r.Status{
 case "supported_for_bounded_review":c.Supported++;return true
 case "not_requested":c.NotRequested++
 case "awaiting_eligible_snapshot":c.AwaitingSnapshot++
 case "association_unresolved":c.AssociationGap++
 case "selected_marker_unavailable":c.MarkerUnavailable++
 case "manual_review_required":c.ManualReview++
 case "endpoint_unavailable":c.EndpointUnavailable++
 case "validation_unavailable":c.ValidationUnavailable++
 default:return false
 }
 c.Pending++
 return true
}

// SummarizeFleetReadiness recomputes workspace readiness from validated
// projections and rejects inconsistent retained history without partial totals.
func SummarizeFleetReadiness(inputs []ReadinessInput,now time.Time) FleetReadinessReport {
 invalid:=EmptyFleetReadiness("invalid_workspace_context")
 if now.IsZero()||len(inputs)>WorkspaceLimit{return invalid}
 outcomes:=[]OutcomeInput{}
 for _,in:=range inputs{outcomes=append(outcomes,in.OutcomeInput)}
 summary:=SummarizeFleetOutcomes(outcomes,now)
 if summary.Status!="review_available"&&summary.Status!="no_followup_requests"{return invalid}
 out:=EmptyFleetReadiness("no_requirements_identified")
 sources:=map[string]*FleetReadinessSource{"native":{Source:"native"},"synthetic":{Source:"synthetic"}}
 pending:=map[string]map[string]bool{"native":{},"synthetic":{}}
 all:=map[string]bool{}
 for _,in:=range inputs{
  w:=in.Workspace
  r:=ReviewInvestigationReadiness(w,in.Followups,in.Tracking,now)
  if r.Status=="invalid_context"{return invalid}
  g:=FleetReadinessWorkspace{Source:w.Source,Code:w.Code}
  src:=sources[w.Source]
  for _,v:=range r.Items{
   if !countReadiness(&g.ReadinessCounts,v)||!countReadiness(&src.ReadinessCounts,v){return invalid}
   if v.Status!="supported_for_bounded_review"{pending[w.Source][v.Device]=true;all[v.Device]=true}
  }
  if g.Total!=r.Total||g.Pending!=r.Pending||g.Supported!=r.Supported{return invalid}
  out.Workspaces=append(out.Workspaces,g)
 }
 sort.Slice(out.Workspaces,func(i,j int)bool{a,b:=out.Workspaces[i],out.Workspaces[j];if a.Source!=b.Source{return a.Source<b.Source};if a.Pending!=b.Pending{return a.Pending>b.Pending};return a.Code<b.Code})
 for _,source:=range []string{"native","synthetic"}{
  s:=sources[source];s.DistinctPendingDevices=len(pending[source]);out.Sources=append(out.Sources,*s)
  if s.Total>0&&out.Status=="no_requirements_identified"{out.Status="bounded_requirements_supported"}
  if s.Pending>0{out.Status="requirements_pending"}
 }
 out.DistinctPendingDevices=len(all)
 return out
}
