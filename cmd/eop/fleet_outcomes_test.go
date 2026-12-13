package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

func TestFleetMaintenanceOutcomes(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	at := n.Add(-80*time.Hour)
	w := restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:at,Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:at,Device:id,Finding:"follow_up_requested"}}}
	other := w
	other.Code = 292
	task := restartHistoryFixture(n,"synthetic")
	s := State{Devices:map[string]Device{id:{ID:id,MaintenanceTasks:[]MaintenanceTask{task}}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{other,w}}
	r := makeFleetProactive(s,n)
	v := r.MaintenanceOutcomes
	if v == nil || v.Status != "review_available" || v.DistinctDevices != 1 || len(v.Workspaces)!=2 || len(v.Sources)!=2 || v.Sources[1].DistinctDevices!=1 || v.Sources[1].Requests!=2 || v.Sources[1].RetainedQuiet!=2 || v.Sources[1].SignatureGap!=2 || v.Workspaces[0].Code!=159 {t.Fatal(v)}
	accountability:=r.Accountability
	if accountability==nil||accountability.Status!="review_available"||len(accountability.Workspaces)!=2||accountability.Sources[1].Unacknowledged!=2||accountability.Sources[1].Pending24h!=2||accountability.Sources[1].OldestPendingHours!=80{t.Fatal(accountability)}
	readiness:=r.Readiness
	if readiness==nil||readiness.Status!="requirements_pending"||readiness.DistinctPendingDevices!=1||len(readiness.Workspaces)!=2||len(readiness.Sources)!=2||readiness.Sources[1].Pending!=2||readiness.Sources[1].NotRequested!=2{t.Fatal(readiness)}
	coordination:=r.Coordination
	if coordination==nil||coordination.Status!="shared_review_available"||coordination.Pending!=2||coordination.SharedGroups!=1||coordination.SharedActions!=2||len(coordination.Groups)!=1||coordination.Groups[0].Device!=id||len(coordination.Groups[0].References)!=2{t.Fatal(coordination)}
	workload:=r.Workload
	if workload==nil||workload.Status!="review_available"||workload.Pending!=2||workload.Ready!=2||workload.SharedGroups!=1||workload.SharedActions!=2||workload.Sources[1].NoOwner.Pending!=2{t.Fatal(workload)}
	gaps:=r.HypothesisGaps
	if gaps==nil||gaps.Status!="review_available"||gaps.Requests!=2||gaps.DistinctDevices!=1||gaps.Unavailable!=2||gaps.Checks!=0||len(gaps.Workspaces)!=2||gaps.Sources[1].Unavailable!=2{t.Fatal(gaps)}
	if gaps.Queue==nil||gaps.Queue.Total!=2||gaps.Queue.ContextReviews!=2||gaps.Queue.Checks!=0||gaps.Queue.Items[0].Kind!="review_coverage"{t.Fatal(gaps.Queue)}
	if r.GapDecisions==nil||r.GapDecisions.Status!="review_available"||r.GapDecisions.Total!=2||r.GapDecisions.Pending!=2||r.GapDecisions.History!=0{t.Fatal(r.GapDecisions)}
	q:=r.MaintenanceEscalation
	if q==nil||q.Status!="review_available"||len(q.Sources)!=2||q.Sources[1].Total!=2||q.Sources[1].Items[0].Code!=159||q.Sources[1].Items[0].Priority!="signature_evidence_gap"{t.Fatal(q)}
	raw,e:=json.Marshal(v);if e!=nil||strings.Contains(string(raw),id){t.Fatal(string(raw),e)}
	var html bytes.Buffer
	if e:=fleetProactiveTemplate.Execute(&html,r);e!=nil||!strings.Contains(html.String(),"Fleet evidence gap decision monitoring")||!strings.Contains(html.String(),"Targeted hypothesis evidence review queue")||!strings.Contains(html.String(),"Fleet hypothesis evidence gaps")||!strings.Contains(html.String(),"Fleet investigation workload")||!strings.Contains(html.String(),"Fleet investigation coordination")||!strings.Contains(html.String(),"Fleet investigation readiness")||!strings.Contains(html.String(),"Fleet accountability monitoring")||!strings.Contains(html.String(),"Fleet maintenance outcomes")||!strings.Contains(html.String(),"Fleet maintenance escalation review")||!strings.Contains(html.String(),"/lab/fleet-workspace-report/synthetic/159"){t.Fatal(e,html.String())}
	sel:=restartknowledge.ClusterSelector{Source:"synthetic",Code:159}
	workspace:=workspaceReport(s,sel,n)
	if workspace.GapDispositions==nil||len(workspace.GapDispositions.Rows)!=1{t.Fatal(workspace.GapDispositions)}
	decision:=restartknowledge.GapDispositionRequest{ExpectedRevision:0,GapDispositionTarget:workspace.GapDispositions.Rows[0].GapDispositionTarget,Decision:"deferred_review"}
	next,_,status:=applyFleetGapDisposition(s,sel,decision,n)
	if status!=200{t.Fatal(status)}
	updated:=makeFleetProactive(next,n)
	if updated.GapDecisions==nil||updated.GapDecisions.Total!=2||updated.GapDecisions.Pending!=1||updated.GapDecisions.Deferred!=1||updated.GapDecisions.History!=1||updated.HypothesisGaps.Queue.Total!=2{t.Fatal(updated.GapDecisions)}
	persisted,err:=json.Marshal(next);if err!=nil{t.Fatal(err)}
	var restored State;if err=json.Unmarshal(persisted,&restored);err!=nil{t.Fatal(err)}
	updated=makeFleetProactive(restored,n)
	if updated.GapDecisions==nil||updated.GapDecisions.Deferred!=1{t.Fatal(updated.GapDecisions)}
	later:=n.Add(time.Second)
	restored.ClusterWorkspaces[1].Revision++
	restored.ClusterWorkspaces[1].Reviews=append(restored.ClusterWorkspaces[1].Reviews,restartknowledge.WorkspaceReview{Revision:3,At:later,Device:id,Finding:"follow_up_requested"})
	updated=makeFleetProactive(restored,later)
	if updated.GapDecisions==nil||updated.GapDecisions.Total!=2||updated.GapDecisions.Pending!=2||updated.GapDecisions.Deferred!=0||updated.GapDecisions.Noncurrent!=1||updated.HypothesisGaps.Queue.Total!=2{t.Fatal(updated.GapDecisions)}
	s.ClusterWorkspaces=append(s.ClusterWorkspaces,w)
	r=makeFleetProactive(s,n)
	v=r.MaintenanceOutcomes
	if r.HypothesisGaps==nil||r.HypothesisGaps.Status!="invalid_workspace_context"||len(r.HypothesisGaps.Workspaces)!=0{t.Fatal(r.HypothesisGaps)}
	if r.GapDecisions==nil||r.GapDecisions.Status!="invalid_workspace_context"||len(r.GapDecisions.Workspaces)!=0{t.Fatal(r.GapDecisions)}
	if r.Workload==nil||r.Workload.Status!="invalid_workspace_context"||len(r.Workload.Sources)!=0{t.Fatal(r.Workload)}
	if r.Coordination==nil||r.Coordination.Status!="invalid_workspace_context"||len(r.Coordination.Groups)!=0{t.Fatal(r.Coordination)}
	if r.Readiness==nil||r.Readiness.Status!="invalid_workspace_context"||len(r.Readiness.Workspaces)!=0{t.Fatal(r.Readiness)}
	if r.Accountability==nil||r.Accountability.Status!="invalid_workspace_context"||len(r.Accountability.Workspaces)!=0{t.Fatal(r.Accountability)}
	if r.MaintenanceEscalation==nil||r.MaintenanceEscalation.Status!="invalid_outcome_context"||len(r.MaintenanceEscalation.Sources)!=0{t.Fatal(r.MaintenanceEscalation)}
	if v==nil||v.Status!="invalid_workspace_context"||len(v.Workspaces)!=0{t.Fatal(v)}
}
