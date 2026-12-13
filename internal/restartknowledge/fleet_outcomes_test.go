package restartknowledge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFleetOutcomes(t *testing.T) {
	n := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	req := n.Add(-time.Hour)
	at := n.Add(-30 * time.Minute)
	review := n.Add(-10 * time.Minute)
	id := "00000000-0000-0000-0000-000000000001"
	makeInput := func(source string, code uint32, basis string) OutcomeInput {
		w := ClusterWorkspace{Source: source, Code: code, OpenedAt: req, Revision: 2, Reviews: []WorkspaceReview{{2, req, id, "follow_up_requested"}}}
		task := FollowupTask{Device: id, Status: "task_available", TaskID: id, Stage: "awaiting_reassessment", Revision: 3, LastActivity: at, Reassessment: "signal_persists", Action: &FollowupAction{At: at, Revision: 3, Outcome: "signal_persists"}}
		if basis == "retained" {
			task.Stage = "investigating"
			task.Revision = 4
			task.LastActivity = review
			task.Reassessment = "not_awaiting"
			task.Action.ReviewedAt = &review
			task.Action.Outcome = "no_current_signal_unverified"
		}
		f := ReviewFollowups(w, []FollowupTask{task}, n)
		f.Rows[0].SignatureReview = &FollowupSignatureReview{Status: "later_cluster_code_observed", MatchingObservations: 1}
		return OutcomeInput{w, f}
	}
	a, b, c := makeInput("native", 159, "live"), makeInput("native", 292, "retained"), makeInput("synthetic", 159, "live")
	c.Followups.Rows[0].SignatureReview = &FollowupSignatureReview{Status: "baseline_unavailable"}
	out := SummarizeFleetOutcomes([]OutcomeInput{c, b, a}, n)
	if out.Status != "review_available" || out.DistinctDevices != 1 || len(out.Workspaces) != 3 || out.Sources[0].DistinctDevices != 1 || out.Sources[0].Requests != 2 || out.Sources[0].LivePersistent != 1 || out.Sources[0].RetainedQuiet != 1 || out.Sources[0].LaterCode != 2 || out.Sources[1].SignatureGap != 1 || out.Workspaces[0].Code != 159 {
		t.Fatal(out)
	}
	raw, _ := json.Marshal(out)
	other, _ := json.Marshal(SummarizeFleetOutcomes([]OutcomeInput{a, b, c}, n))
	if string(raw) != string(other) || strings.Contains(string(raw), id) {
		t.Fatal(string(raw))
	}
	for _, tc := range []struct {
		name   string
		mutate func(*OutcomeInput)
	}{
		{"wrong revision", func(v *OutcomeInput) { v.Followups.Rows[0].RequestRevision++ }},
		{"wrong count", func(v *OutcomeInput) { v.Followups.Total++ }},
		{"wrong request time", func(v *OutcomeInput) { v.Followups.Rows[0].RequestedAt = n }},
		{"future action", func(v *OutcomeInput) {
			v.Followups.Rows[0].ActionReview.ActionAt = &n
			future := n.Add(time.Second)
			v.Followups.Rows[0].ActionReview.ActionAt = &future
		}},
		{"unknown basis", func(v *OutcomeInput) { v.Followups.Rows[0].ActionReview.Basis = "mixed" }},
		{"bad signature count", func(v *OutcomeInput) {
			v.Followups.Rows[0].SignatureReview = &FollowupSignatureReview{Status: "later_cluster_code_observed"}
		}},
		{"bad status", func(v *OutcomeInput) { v.Followups.Rows[0].ActionReview.Status = "verified_fixed" }},
		{"retained without review", func(v *OutcomeInput) { v.Followups.Rows[0].ActionReview.Basis = "retained_operator_review" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := makeInput("native", 159, "live")
			tc.mutate(&v)
			r := SummarizeFleetOutcomes([]OutcomeInput{v}, n)
			if r.Status != "invalid_workspace_context" || len(r.Workspaces) != 0 || r.DistinctDevices != 0 {
				t.Fatal(r)
			}
		})
	}
	if r := SummarizeFleetOutcomes([]OutcomeInput{a, a}, n); r.Status != "invalid_workspace_context" {
		t.Fatal(r)
	}
	if r := SummarizeFleetOutcomes(nil, n); r.Status != "no_followup_requests" || len(r.Sources) != 2 {
		t.Fatal(r)
	}
}
