package restartknowledge

import (
 "sort"
 "time"
)

const FleetOwnerDisplayLimit = 20

type AccountabilityCounts struct {
 Requests int `json:"cluster_endpoint_requests"`
 Acknowledged int `json:"acknowledged"`
 Unacknowledged int `json:"unacknowledged"`
 Changed int `json:"review_changed"`
 OutsideQueue int `json:"outside_actionable_queue"`
 Pending24h int `json:"pending_review_at_least_24h"`
 Pending7d int `json:"pending_review_at_least_7d"`
 OldestPendingHours int64 `json:"oldest_pending_request_hours"`
}
type OwnerWorkload struct {
 Owner string `json:"reported_owner"`
 Requests int `json:"acknowledged_cluster_endpoint_requests"`
}
type AccountabilitySource struct {
 Source string `json:"source_class"`
 AccountabilityCounts
 Owners []OwnerWorkload `json:"reported_owners"`
 OwnerTotal int `json:"reported_owner_total"`
 OwnerOmitted int `json:"reported_owners_omitted"`
}
type WorkspaceAccountability struct {
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 AccountabilityCounts
}
type FleetAccountabilityReport struct {
 Status string `json:"status"`
 Sources []AccountabilitySource `json:"sources"`
 Workspaces []WorkspaceAccountability `json:"workspaces"`
 Limitation string `json:"limitation"`
}

func EmptyFleetAccountability(status string) FleetAccountabilityReport {
 return FleetAccountabilityReport{Status:status,Sources:[]AccountabilitySource{},Workspaces:[]WorkspaceAccountability{},Limitation:"Read-only lab summary of latest cluster-endpoint requests, including rows outside the 20-item actionable queue. Counts may overlap across workspaces. Owner labels are reported, not authenticated assignments. Age is elapsed time since the latest request, not time since reason change or an SLA breach. Seven-day counts are a subset of 24-hour counts. No verified recovery or notification."}
}

func addAccountability(c *AccountabilityCounts,status string,age time.Duration,outside bool){
 c.Requests++
 if outside{c.OutsideQueue++}
 switch status{
 case "acknowledged":c.Acknowledged++;return
 case "unacknowledged":c.Unacknowledged++
 case "review_changed":c.Changed++
 }
 if age>=24*time.Hour{c.Pending24h++}
 if age>=7*24*time.Hour{c.Pending7d++}
 hours:=int64(age/time.Hour);if hours>c.OldestPendingHours{c.OldestPendingHours=hours}
}

// SummarizeFleetAccountability shares validated workspace projections with
// fleet outcomes. It includes all bounded rows, without expanding mutation access.
func SummarizeFleetAccountability(inputs []OutcomeInput,now time.Time) FleetAccountabilityReport {
 invalid:=EmptyFleetAccountability("invalid_workspace_context")
 summary:=SummarizeFleetOutcomes(inputs,now)
 if summary.Status!="review_available"&&summary.Status!="no_followup_requests"{return invalid}
 out:=EmptyFleetAccountability(summary.Status)
 sources:=map[string]*AccountabilitySource{"native":{Source:"native",Owners:[]OwnerWorkload{}},"synthetic":{Source:"synthetic",Owners:[]OwnerWorkload{}}}
 owners:=map[string]map[string]int{"native":{},"synthetic":{}}
 for _,in:=range inputs{
  w:=in.Workspace
  a:=reviewAccountability(w,in.Followups,now,WorkspaceReviewLimit)
  if a.Status!="review_available"&&a.Status!="no_followup_requests"||len(a.Rows)!=in.Followups.Total{return invalid}
  requested:=map[string]time.Time{}
  for _,r:=range in.Followups.Rows{requested[r.Device]=r.RequestedAt}
  g:=WorkspaceAccountability{Source:w.Source,Code:w.Code}
  src:=sources[w.Source]
  for i,r:=range a.Rows{
   at,ok:=requested[r.Device];if !ok{return invalid}
   age:=now.Sub(at)
   addAccountability(&g.AccountabilityCounts,r.Status,age,i>=WorkspaceEscalationLimit)
   addAccountability(&src.AccountabilityCounts,r.Status,age,i>=WorkspaceEscalationLimit)
   if r.Current!=nil{owners[w.Source][r.Current.Owner]++}
  }
  out.Workspaces=append(out.Workspaces,g)
 }
 sort.Slice(out.Workspaces,func(i,j int)bool{a,b:=out.Workspaces[i],out.Workspaces[j];if a.Source!=b.Source{return a.Source<b.Source};return a.Code<b.Code})
 for _,source:=range []string{"native","synthetic"}{
  s:=sources[source]
  for owner,n:=range owners[source]{s.Owners=append(s.Owners,OwnerWorkload{owner,n})}
  sort.Slice(s.Owners,func(i,j int)bool{a,b:=s.Owners[i],s.Owners[j];if a.Requests!=b.Requests{return a.Requests>b.Requests};return a.Owner<b.Owner})
  s.OwnerTotal=len(s.Owners)
  if len(s.Owners)>FleetOwnerDisplayLimit{s.OwnerOmitted=len(s.Owners)-FleetOwnerDisplayLimit;s.Owners=s.Owners[:FleetOwnerDisplayLimit]}
  out.Sources=append(out.Sources,*s)
 }
 return out
}
