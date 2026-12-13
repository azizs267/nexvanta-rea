package restartknowledge

import (
 "sort"
 "time"
)

const WorkspaceEscalationLimit = 20

type WorkspaceEscalationItem struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 RequestedAt time.Time `json:"requested_at"`
 Priority string `json:"review_priority"`
 Reasons []EscalationReason `json:"reasons"`
}

type WorkspaceEscalation struct {
 Status string `json:"status"`
 Total int `json:"candidate_endpoints"`
 Omitted int `json:"omitted_endpoints"`
 Items []WorkspaceEscalationItem `json:"items"`
 Limitation string `json:"limitation"`
}

// ReviewWorkspaceEscalation uses only the validated latest request projection.
// It does not mutate tasks, dispatch messages or establish an SLA breach.
func ReviewWorkspaceEscalation(w ClusterWorkspace, f FollowupReport, now time.Time) WorkspaceEscalation {
 return reviewWorkspaceEscalation(w,f,now,WorkspaceEscalationLimit)
}

func reviewWorkspaceEscalation(w ClusterWorkspace,f FollowupReport,now time.Time,limit int) WorkspaceEscalation {
 out:=WorkspaceEscalation{Status:"invalid_outcome_context",Items:[]WorkspaceEscalationItem{},Limitation:"Review order only, not severity or an SLA breach. Latest request per endpoint in this workspace. Equal priority uses oldest latest request first. Historical outcomes remain historical; no verified recovery or automatic execution. Up to 20 endpoints displayed."}
 summary:=SummarizeFleetOutcomes([]OutcomeInput{{Workspace:w,Followups:f}},now)
 if summary.Status!="review_available"&&summary.Status!="no_followup_requests"{return out}
 items:=[]WorkspaceEscalationItem{}
 for _,r:=range f.Rows{
  c:=OutcomeCounts{}
  if !countOutcome(&c,r)||!validEscalationCounts(c,1){return out}
  reasons:=escalationReasons(c)
  if len(reasons)==0{return out}
  items=append(items,WorkspaceEscalationItem{Device:r.Device,RequestRevision:r.RequestRevision,RequestedAt:r.RequestedAt.UTC(),Priority:reasons[0].Kind,Reasons:reasons})
 }
 sort.Slice(items,func(i,j int)bool{
  a,b:=items[i],items[j]
  if a.Priority!=b.Priority{return escalationRank(a.Priority)<escalationRank(b.Priority)}
  if !a.RequestedAt.Equal(b.RequestedAt){return a.RequestedAt.Before(b.RequestedAt)}
  return a.Device<b.Device
 })
 out.Total=len(items);out.Status="no_followup_requests"
 if out.Total>0{out.Status="review_available"}
 if len(items)>limit{out.Omitted=len(items)-limit;items=items[:limit]}
 out.Items=items
 return out
}
