package main

import (
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

// Reuse validated read-only workspace projections. Reject invalid retained
// history before producing a partial fleet summary.
func makeFleetInvestigationInputs(s State, now time.Time) ([]restartknowledge.OutcomeInput, []restartknowledge.ReadinessInput, bool) {
 if _,ok:=workspaceIndex(s,restartknowledge.ClusterSelector{},now);!ok{return nil,nil,false}
 inputs:=make([]restartknowledge.OutcomeInput,0,len(s.ClusterWorkspaces))
 readiness:=make([]restartknowledge.ReadinessInput,0,len(s.ClusterWorkspaces))
 for _,w:=range s.ClusterWorkspaces{
  in:=restartknowledge.OutcomeInput{Workspace:w,Followups:makeWorkspaceFollowups(s,w,now)}
  inputs=append(inputs,in)
  readiness=append(readiness,restartknowledge.ReadinessInput{OutcomeInput:in,Tracking:makeCollectionTrackingReport(s,w,in.Followups,now)})
 }
 return inputs,readiness,true
}

func summarizeFleetInvestigationReports(inputs []restartknowledge.OutcomeInput,readiness []restartknowledge.ReadinessInput,ok bool,now time.Time) (restartknowledge.FleetOutcomeReport, restartknowledge.FleetAccountabilityReport, restartknowledge.FleetReadinessReport, restartknowledge.FleetCoordination, restartknowledge.FleetInvestigationWorkload) {
 if !ok{return restartknowledge.EmptyFleetOutcomes("invalid_workspace_context"),restartknowledge.EmptyFleetAccountability("invalid_workspace_context"),restartknowledge.EmptyFleetReadiness("invalid_workspace_context"),restartknowledge.EmptyFleetCoordination("invalid_workspace_context"),restartknowledge.EmptyInvestigationWorkload("invalid_workspace_context")}
 return restartknowledge.SummarizeFleetOutcomes(inputs,now),restartknowledge.SummarizeFleetAccountability(inputs,now),restartknowledge.SummarizeFleetReadiness(readiness,now),restartknowledge.CoordinateFleetInvestigations(readiness,now),restartknowledge.SummarizeInvestigationWorkload(readiness,now)
}

func makeFleetInvestigationReports(s State,now time.Time) (restartknowledge.FleetOutcomeReport, restartknowledge.FleetAccountabilityReport, restartknowledge.FleetReadinessReport, restartknowledge.FleetCoordination, restartknowledge.FleetInvestigationWorkload) {
 inputs,readiness,ok:=makeFleetInvestigationInputs(s,now)
 return summarizeFleetInvestigationReports(inputs,readiness,ok,now)
}

func makeFleetOutcomeReports(s State, now time.Time) (restartknowledge.FleetOutcomeReport, restartknowledge.FleetAccountabilityReport) {
 outcomes, accountability, _, _, _ := makeFleetInvestigationReports(s,now)
 return outcomes,accountability
}

func makeFleetOutcomes(s State, now time.Time) restartknowledge.FleetOutcomeReport {
 outcomes, _ := makeFleetOutcomeReports(s, now)
 return outcomes
}
