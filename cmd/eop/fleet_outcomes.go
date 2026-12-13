package main

import (
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

// Reuse validated read-only workspace projections. Reject invalid retained
// history before producing a partial fleet summary.
func makeFleetOutcomes(s State, now time.Time) restartknowledge.FleetOutcomeReport {
	if _, ok := workspaceIndex(s, restartknowledge.ClusterSelector{}, now); !ok {
		return restartknowledge.EmptyFleetOutcomes("invalid_workspace_context")
	}
	inputs := make([]restartknowledge.OutcomeInput, 0, len(s.ClusterWorkspaces))
	for _, w := range s.ClusterWorkspaces {
		inputs = append(inputs, restartknowledge.OutcomeInput{
			Workspace: w,
			Followups: makeWorkspaceFollowups(s, w, now),
		})
	}
	return restartknowledge.SummarizeFleetOutcomes(inputs, now)
}
