package restartknowledge

import (
	"sort"
	"time"
)

type OutcomeInput struct {
	Workspace ClusterWorkspace
	Followups FollowupReport
}

type OutcomeCounts struct {
	Requests               int `json:"cluster_endpoint_requests"`
	NoAction               int `json:"no_post_request_action"`
	TaskUnavailable        int `json:"task_context_unavailable"`
	InvalidAction          int `json:"invalid_action_context"`
	LivePending            int `json:"live_observation_pending"`
	LivePersistent         int `json:"live_persistent_signal"`
	LiveQuiet              int `json:"live_no_signal_unverified"`
	LiveUnavailable        int `json:"live_evidence_unavailable"`
	RetainedPending        int `json:"retained_observation_pending"`
	RetainedPersistent     int `json:"retained_persistent_signal"`
	RetainedQuiet          int `json:"retained_no_signal_unverified"`
	RetainedUnavailable    int `json:"retained_evidence_unavailable"`
	LaterCode              int `json:"later_cluster_code_observed"`
	NoCodeUnverified       int `json:"no_cluster_code_observed_unverified"`
	SignatureGap           int `json:"signature_evidence_gap"`
	SignatureNotApplicable int `json:"signature_not_applicable"`
}

type WorkspaceOutcome struct {
	Source string `json:"source_class"`
	Code   uint32 `json:"code"`
	OutcomeCounts
}

type SourceOutcome struct {
	Source          string `json:"source_class"`
	DistinctDevices int    `json:"distinct_requested_devices"`
	OutcomeCounts
}

type FleetOutcomeReport struct {
	Status          string             `json:"status"`
	DistinctDevices int                `json:"distinct_requested_devices"`
	Sources         []SourceOutcome    `json:"sources"`
	Workspaces      []WorkspaceOutcome `json:"workspaces"`
	Limitation      string             `json:"limitation"`
}

func EmptyFleetOutcomes(status string) FleetOutcomeReport {
	return FleetOutcomeReport{Status: status, Sources: []SourceOutcome{}, Workspaces: []WorkspaceOutcome{}, Limitation: "Latest request per cluster and endpoint. Outcome counts are cluster-endpoint pairs, not unique repairs; the same endpoint can occur in multiple workspaces. Distinct endpoint counts are separate. Retained operator reviews are not live reassessments. Signature counts are independent of rule outcomes. No signal or code absence is not verified recovery. Read-only lab summary."}
}

// countOutcome consumes the validated projection, not raw task history.
func countOutcome(c *OutcomeCounts, r FollowupRow) bool {
	a := r.ActionReview
	c.Requests++
	switch a.Status {
	case "no_reported_action", "no_post_request_action":
		if a.Basis != "" || a.ActionAt != nil || r.SignatureReview != nil {
			return false
		}
		c.NoAction++
	case "task_context_unavailable":
		if a.Basis != "" || a.ActionAt != nil || r.SignatureReview != nil {
			return false
		}
		c.TaskUnavailable++
	case "invalid_action_context":
		if a.Basis != "" || a.ActionAt != nil || r.SignatureReview != nil {
			return false
		}
		c.InvalidAction++
	case "persistent_signal_observed", "no_signal_unverified", "observation_pending", "evidence_unavailable":
		if a.ActionAt == nil || !a.ActionAt.After(r.RequestedAt) || a.ActionRevision < 3 || a.ActionRevision > r.TaskRevision || r.Status != "task_available" {
			return false
		}
		switch a.Basis {
		case "current_rule_reassessment":
			if a.ReviewedAt != nil || r.Stage != "awaiting_reassessment" || a.ActionRevision != r.TaskRevision || a.Outcome != r.Reassessment {
				return false
			}
			switch a.Status {
			case "persistent_signal_observed":
				c.LivePersistent++
			case "no_signal_unverified":
				c.LiveQuiet++
			case "observation_pending":
				c.LivePending++
			case "evidence_unavailable":
				c.LiveUnavailable++
			}
		case "retained_operator_review":
			if a.ReviewedAt == nil || a.ReviewedAt.Before(*a.ActionAt) || a.ActionRevision >= r.TaskRevision || (r.Stage != "assigned" && r.Stage != "investigating") {
				return false
			}
			switch a.Status {
			case "persistent_signal_observed":
				c.RetainedPersistent++
			case "no_signal_unverified":
				c.RetainedQuiet++
			case "observation_pending":
				c.RetainedPending++
			case "evidence_unavailable":
				c.RetainedUnavailable++
			}
		default:
			return false
		}
	default:
		return false
	}
	if r.SignatureReview == nil {
		if a.ActionAt != nil {
			c.SignatureGap++
		} else {
			c.SignatureNotApplicable++
		}
		return true
	}
	s := r.SignatureReview
	if s.MatchingObservations < 0 || s.MatchingObservations > MaxSignatures {
		return false
	}
	switch s.Status {
	case "later_cluster_code_observed":
		if s.MatchingObservations == 0 {
			return false
		}
		c.LaterCode++
	case "no_cluster_code_observed_unverified":
		if s.MatchingObservations != 0 {
			return false
		}
		c.NoCodeUnverified++
	case "baseline_unavailable", "cluster_code_not_in_baseline", "later_evidence_unavailable", "record_identity_overlap_unresolved", "invalid_signature_context":
		if s.MatchingObservations != 0 {
			return false
		}
		c.SignatureGap++
	default:
		return false
	}
	return true
}

func SummarizeFleetOutcomes(inputs []OutcomeInput, now time.Time) FleetOutcomeReport {
	invalid := EmptyFleetOutcomes("invalid_workspace_context")
	if now.IsZero() || len(inputs) > WorkspaceLimit {
		return invalid
	}
	out := EmptyFleetOutcomes("no_followup_requests")
	seen := map[struct {
		source string
		code   uint32
	}]bool{}
	all := map[string]bool{}
	distinct := map[string]map[string]bool{"native": {}, "synthetic": {}}
	sources := map[string]*SourceOutcome{"native": {Source: "native"}, "synthetic": {Source: "synthetic"}}
	for _, in := range inputs {
		w, f := in.Workspace, in.Followups
		key := struct {
			source string
			code   uint32
		}{w.Source, w.Code}
		if !ValidWorkspace(w, now) || seen[key] {
			return invalid
		}
		seen[key] = true
		expected := map[string]WorkspaceReview{}
		counts := map[string]int{}
		for _, r := range w.Reviews {
			if r.Finding == "follow_up_requested" {
				expected[r.Device] = r
				counts[r.Device]++
			}
		}
		if f.Total != len(expected) || len(f.Rows) != len(expected) || (len(expected) > 0 && f.Status != "review_available") || (len(expected) == 0 && f.Status != "no_followup_requests") {
			return invalid
		}
		g := WorkspaceOutcome{Source: w.Source, Code: w.Code}
		for _, r := range f.Rows {
			e, ok := expected[r.Device]
			if !ok || !e.At.Equal(r.RequestedAt) || e.Revision != r.RequestRevision || r.Requests != counts[r.Device] {
				return invalid
			}
			delete(expected, r.Device)
			if r.ActionReview.ActionAt != nil && r.ActionReview.ActionAt.After(now) || r.ActionReview.ReviewedAt != nil && r.ActionReview.ReviewedAt.After(now) {
				return invalid
			}
			if !countOutcome(&g.OutcomeCounts, r) || !countOutcome(&sources[w.Source].OutcomeCounts, r) {
				return invalid
			}
			all[r.Device] = true
			distinct[w.Source][r.Device] = true
		}
		out.Workspaces = append(out.Workspaces, g)
	}
	sort.Slice(out.Workspaces, func(i, j int) bool {
		a, b := out.Workspaces[i], out.Workspaces[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return a.Code < b.Code
	})
	for _, s := range []string{"native", "synthetic"} {
		v := sources[s]
		v.DistinctDevices = len(distinct[s])
		out.Sources = append(out.Sources, *v)
	}
	out.DistinctDevices = len(all)
	if len(all) > 0 {
		out.Status = "review_available"
	}
	return out
}
