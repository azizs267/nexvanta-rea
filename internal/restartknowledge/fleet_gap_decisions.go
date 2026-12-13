package restartknowledge

import "sort"

// Counts cover every current opportunity before the workspace display cap.
// Noncurrent counts describe the latest decision for each noncurrent target,
// while History counts every retained decision event.
type GapDecisionCounts struct {
 Total int `json:"review_opportunities"`
 Pending int `json:"decisions_pending"`
 Reviewed int `json:"reviewed_gap"`
 Followup int `json:"followup_required"`
 Manual int `json:"manual_review_required"`
 Deferred int `json:"deferred_review"`
 Noncurrent int `json:"noncurrent_decisions"`
 History int `json:"history_events"`
 Omitted int `json:"omitted_workspace_opportunities"`
 Aging GapReviewAgingCounts `json:"review_aging"`
}
func (c GapDecisionCounts) current() int { return c.Reviewed+c.Followup+c.Manual+c.Deferred }
func (c *GapDecisionCounts) record(decision string) bool {
 switch decision {case "reviewed_gap":c.Reviewed++;case "followup_required":c.Followup++;case "manual_review_required":c.Manual++;case "deferred_review":c.Deferred++;default:return false};return true
}
func validGapDecisionCounts(c GapDecisionCounts) bool {
 for _,n:=range []int{c.Total,c.Pending,c.Reviewed,c.Followup,c.Manual,c.Deferred,c.Noncurrent,c.History,c.Omitted}{if n<0||n>448{return false}}
 if c.History>GapDispositionLimit||c.current()+c.Noncurrent>c.History||c.Pending+c.current()!=c.Total{return false}
 omitted:=c.Total-HypothesisGapQueueLimit;if omitted<0{omitted=0};return c.Omitted==omitted&&c.Aging.valid(c)
}
func addGapDecisions(a *GapDecisionCounts,b GapDecisionCounts){
 a.Total+=b.Total;a.Pending+=b.Pending;a.Reviewed+=b.Reviewed;a.Followup+=b.Followup;a.Manual+=b.Manual;a.Deferred+=b.Deferred;a.Noncurrent+=b.Noncurrent;a.History+=b.History;a.Omitted+=b.Omitted;a.Aging.add(b.Aging)
}
type GapDecisionWorkspace struct {
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 GapDecisionCounts
}
type GapDecisionSource struct {
 Source string `json:"source_class"`
 GapDecisionCounts
}
type FleetGapDecisions struct {
 Status string `json:"status"`
 GapDecisionCounts
 Sources []GapDecisionSource `json:"sources"`
 Workspaces []GapDecisionWorkspace `json:"workspaces"`
 Limitation string `json:"limitation"`
}
func EmptyFleetGapDecisions(status string) FleetGapDecisions {
 return FleetGapDecisions{Status:status,Sources:[]GapDecisionSource{},Workspaces:[]GapDecisionWorkspace{},Limitation:"Reported decisions only. Pending means no matching current decision, not an unresolved evidence count. Reviewed and deferred opportunities remain in the evidence queue. Noncurrent latest decisions and all retained history events are separate. Counts overlap across workspaces; omitted workspace opportunities still count. No diagnosis, inspection or closure is verified."}
}

// Reconcile full workspace decision partitions to the already validated fleet
// evidence summary. Do not infer counts from its truncated display queue.
func SummarizeFleetGapDecisions(gaps FleetHypothesisGaps, rows []GapDecisionWorkspace) FleetGapDecisions {
 invalid:=EmptyFleetGapDecisions("invalid_workspace_context")
 if (gaps.Status!="review_available"&&gaps.Status!="no_endpoint_requests")||gaps.Queue==nil||len(rows)>32||len(rows)!=len(gaps.Workspaces){return invalid}
 type key struct{source string;code uint32}
 expected:=map[key]HypothesisGapWorkspace{}
 for _,w:=range gaps.Workspaces{
  k:=key{w.Source,w.Code};if _,ok:=expected[k];ok||w.Code==0||(w.Source!="native"&&w.Source!="synthetic")||w.Requests<0||w.Requests>64||w.Opportunities<w.Requests||w.Opportunities>w.Requests*7{return invalid};expected[k]=w
 }
 out:=EmptyFleetGapDecisions("no_review_opportunities")
 sources:=map[string]*GapDecisionSource{"native":{Source:"native"},"synthetic":{Source:"synthetic"}}
 for _,r:=range rows{
  k:=key{r.Source,r.Code};workspace,ok:=expected[k];if !ok||!validGapDecisionCounts(r.GapDecisionCounts)||r.Total!=workspace.Opportunities{return invalid};delete(expected,k)
  addGapDecisions(&out.GapDecisionCounts,r.GapDecisionCounts);addGapDecisions(&sources[r.Source].GapDecisionCounts,r.GapDecisionCounts);out.Workspaces=append(out.Workspaces,r)
 }
 if out.Total!=gaps.Queue.Total{return invalid}
 for _,source:=range []string{"native","synthetic"}{out.Sources=append(out.Sources,*sources[source])}
 sort.Slice(out.Workspaces,func(i,j int)bool{a,b:=out.Workspaces[i],out.Workspaces[j];if a.Source!=b.Source{return a.Source<b.Source};if a.Aging.Due()!=b.Aging.Due(){return a.Aging.Due()>b.Aging.Due()};if a.Pending!=b.Pending{return a.Pending>b.Pending};if a.Noncurrent!=b.Noncurrent{return a.Noncurrent>b.Noncurrent};return a.Code<b.Code})
 if out.Total>0{out.Status="review_available"}
 return out
}
