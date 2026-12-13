package restartknowledge

import (
	"encoding/json"
	"testing"
)

func TestFleetEscalation(t *testing.T) {
	w := func(source string, code uint32, c OutcomeCounts) WorkspaceOutcome {
		return WorkspaceOutcome{source, code, c}
	}
	rows := []WorkspaceOutcome{
		w("native", 50, OutcomeCounts{Requests: 1, LiveQuiet: 1, LaterCode: 1}),
		w("native", 20, OutcomeCounts{Requests: 2, LivePersistent: 2, SignatureGap: 2}),
		w("native", 10, OutcomeCounts{Requests: 1, LivePersistent: 1, SignatureGap: 1}),
		w("native", 30, OutcomeCounts{Requests: 1, RetainedPersistent: 1, NoCodeUnverified: 1}),
		w("native", 40, OutcomeCounts{Requests: 1, TaskUnavailable: 1, SignatureNotApplicable: 1}),
		w("native", 60, OutcomeCounts{Requests: 1, NoAction: 1, SignatureNotApplicable: 1}),
		w("native", 70, OutcomeCounts{Requests: 1, LivePending: 1, NoCodeUnverified: 1}),
		w("native", 80, OutcomeCounts{Requests: 1, RetainedQuiet: 1, NoCodeUnverified: 1}),
		w("synthetic", 159, OutcomeCounts{Requests: 1, LivePersistent: 1, LaterCode: 1}),
	}
	in := FleetOutcomeReport{Status: "review_available", Workspaces: rows}
	r := ReviewFleetEscalation(in)
	if r.Status != "review_available" || len(r.Sources) != 2 || r.Sources[0].Total != 8 || r.Sources[1].Total != 1 {
		t.Fatal(r)
	}
	for i, code := range []uint32{50, 20, 10, 30, 40, 60, 70, 80} {
		if r.Sources[0].Items[i].Code != code {
			t.Fatal(r)
		}
	}
	if r.Sources[0].Items[0].Priority != "later_numeric_code" || len(r.Sources[0].Items[0].Reasons) != 2 || r.Sources[0].Items[0].Reasons[1].Kind != "quiet_rule_unverified" || r.Sources[0].Items[3].Priority != "historical_persistence" {
		t.Fatal(r)
	}
	reverse := append([]WorkspaceOutcome{}, rows...)
	for i, j := 0, len(reverse)-1; i < j; i, j = i+1, j-1 {
		reverse[i], reverse[j] = reverse[j], reverse[i]
	}
	a, _ := json.Marshal(r)
	b, _ := json.Marshal(ReviewFleetEscalation(FleetOutcomeReport{Status: in.Status, Workspaces: reverse}))
	if string(a) != string(b) {
		t.Fatal("unstable order")
	}
	for _, tc := range []struct {
		name   string
		change func(*FleetOutcomeReport)
	}{
		{"duplicate", func(v *FleetOutcomeReport) { v.Workspaces = append(v.Workspaces, v.Workspaces[0]) }},
		{"source", func(v *FleetOutcomeReport) { v.Workspaces[0].Source = "mixed" }},
		{"zero code", func(v *FleetOutcomeReport) { v.Workspaces[0].Code = 0 }},
		{"negative", func(v *FleetOutcomeReport) { v.Workspaces[0].LiveQuiet = -1 }},
		{"action sum", func(v *FleetOutcomeReport) { v.Workspaces[0].NoAction = 1 }},
		{"signature sum", func(v *FleetOutcomeReport) { v.Workspaces[0].SignatureGap = 1 }},
		{"signature without action", func(v *FleetOutcomeReport) { v.Workspaces[5].SignatureNotApplicable = 0; v.Workspaces[5].LaterCode = 1 }},
		{"bound", func(v *FleetOutcomeReport) { v.Workspaces[0].Requests = 65 }},
		{"invalid status", func(v *FleetOutcomeReport) { v.Status = "invalid_workspace_context" }},
		{"empty status contradiction", func(v *FleetOutcomeReport) { v.Status = "no_followup_requests" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := in
			v.Workspaces = append([]WorkspaceOutcome{}, rows...)
			tc.change(&v)
			q := ReviewFleetEscalation(v)
			if q.Status != "invalid_outcome_context" || len(q.Sources) != 0 {
				t.Fatal(q)
			}
		})
	}
}

func TestEscalationLimit(t *testing.T) {
	in := FleetOutcomeReport{Status: "review_available"}
	for i := 10; i >= 1; i-- {
		in.Workspaces = append(in.Workspaces, WorkspaceOutcome{Source: "native", Code: uint32(i), OutcomeCounts: OutcomeCounts{Requests: 1, NoAction: 1, SignatureNotApplicable: 1}})
	}
	r := ReviewFleetEscalation(in)
	s := r.Sources[0]
	if s.Total != 10 || s.Omitted != 2 || len(s.Items) != 8 || s.Items[0].Code != 1 || s.Items[7].Code != 8 {
		t.Fatal(s)
	}
	r = ReviewFleetEscalation(FleetOutcomeReport{Status: "no_followup_requests"})
	if r.Status != "no_followup_requests" || len(r.Sources) != 2 || len(r.Sources[0].Items) != 0 {
		t.Fatal(r)
	}
}
