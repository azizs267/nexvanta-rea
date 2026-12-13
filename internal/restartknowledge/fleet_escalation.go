package restartknowledge

import "sort"

const EscalationLimit = 8

type EscalationReason struct {
	Kind  string `json:"kind"`
	Count int    `json:"cluster_endpoint_count"`
	Check string `json:"check"`
}

type EscalationItem struct {
	Code     uint32             `json:"code"`
	Requests int                `json:"cluster_endpoint_requests"`
	Priority string             `json:"review_priority"`
	Reasons  []EscalationReason `json:"reasons"`
}

type EscalationSource struct {
	Source  string           `json:"source_class"`
	Total   int              `json:"candidate_workspaces"`
	Omitted int              `json:"omitted_workspaces"`
	Items   []EscalationItem `json:"items"`
}

type FleetEscalation struct {
	Status     string             `json:"status"`
	Sources    []EscalationSource `json:"sources"`
	Limitation string             `json:"limitation"`
}

// Both partitions must independently reconcile to the number of requests.
func validEscalationCounts(c OutcomeCounts, max int) bool {
	if c.Requests < 0 || c.Requests > max {
		return false
	}
	action := []int{c.NoAction, c.TaskUnavailable, c.InvalidAction, c.LivePending, c.LivePersistent, c.LiveQuiet, c.LiveUnavailable, c.RetainedPending, c.RetainedPersistent, c.RetainedQuiet, c.RetainedUnavailable}
	signature := []int{c.LaterCode, c.NoCodeUnverified, c.SignatureGap, c.SignatureNotApplicable}
	for _, partition := range [][]int{action, signature} {
		sum := 0
		for _, n := range partition {
			if n < 0 || n > c.Requests {
				return false
			}
			sum += n
		}
		if sum != c.Requests {
			return false
		}
	}
	return c.SignatureNotApplicable == c.NoAction+c.TaskUnavailable+c.InvalidAction
}

func escalationReasons(c OutcomeCounts) []EscalationReason {
	reasons := []EscalationReason{}
	add := func(kind string, count int, check string) {
		if count > 0 {
			reasons = append(reasons, EscalationReason{kind, count, check})
		}
	}
	add("later_numeric_code", c.LaterCode, "Compare later selected-code evidence with the action baseline; review record identity and original crash evidence.")
	add("live_persistent_signal", c.LivePersistent, "Review current same-source restart evidence before repeating reported maintenance.")
	add("historical_persistence", c.RetainedPersistent, "Review retained persistent outcomes; obtain fresh evidence before treating them as current.")
	add("task_or_rule_evidence_gap", c.TaskUnavailable+c.InvalidAction+c.LiveUnavailable+c.RetainedUnavailable, "Review unavailable task history or incomplete rule observations before interpreting progress.")
	add("signature_evidence_gap", c.SignatureGap, "Obtain eligible baseline and later signature evidence; resolve record conflicts if present.")
	add("action_not_reported", c.NoAction, "Review the latest follow-up request and whether a new action needs to be reported.")
	add("observation_pending", c.LivePending+c.RetainedPending, "Check required observation windows and obtain fresh eligible evidence; retained pending outcomes may be outdated.")
	add("quiet_rule_unverified", c.LiveQuiet+c.RetainedQuiet, "Review observation coverage; a no-signal outcome does not verify recovery.")
	add("code_absence_unverified", c.NoCodeUnverified, "Review bounded signature coverage; absence of the selected code does not verify repair.")
	return reasons
}

func escalationRank(kind string) int {
	return map[string]int{"later_numeric_code": 0, "live_persistent_signal": 1, "historical_persistence": 2, "task_or_rule_evidence_gap": 3, "signature_evidence_gap": 4, "action_not_reported": 5, "observation_pending": 6, "quiet_rule_unverified": 7, "code_absence_unverified": 8}[kind]
}

// ReviewFleetEscalation prioritizes validated workspace outcome projections.
// Reasons overlap across the action and signature partitions and are not summed.
func ReviewFleetEscalation(report FleetOutcomeReport) FleetEscalation {
	out := FleetEscalation{Status: "invalid_outcome_context", Sources: []EscalationSource{}, Limitation: "Read-only review ordering, not severity, failure probability, SLA breach, dispatched notification or repair. One row per workspace; reasons may overlap. Native and synthetic sources are separate. Current observations precede historical persistence, evidence gaps, missing actions, pending observations and unverified quiet outcomes. Up to eight workspaces per source."}
	if (report.Status != "review_available" && report.Status != "no_followup_requests") || len(report.Workspaces) > WorkspaceLimit {
		return out
	}
	seen := map[struct {
		source string
		code   uint32
	}]bool{}
	total := 0
	for _, w := range report.Workspaces {
		k := struct {
			source string
			code   uint32
		}{w.Source, w.Code}
		if !validWorkspaceKey(w.Source, w.Code) || seen[k] || !validEscalationCounts(w.OutcomeCounts, WorkspaceReviewLimit) {
			return out
		}
		seen[k] = true
		total += w.Requests
	}
	if (total > 0) != (report.Status == "review_available") {
		return out
	}
	out.Status = "no_followup_requests"
	for _, source := range []string{"native", "synthetic"} {
		s := EscalationSource{Source: source, Items: []EscalationItem{}}
		for _, w := range report.Workspaces {
			if w.Source != source || w.Requests == 0 {
				continue
			}
			reasons := escalationReasons(w.OutcomeCounts)
			s.Items = append(s.Items, EscalationItem{w.Code, w.Requests, reasons[0].Kind, reasons})
		}
		sort.Slice(s.Items, func(i, j int) bool {
			a, b := s.Items[i], s.Items[j]
			if a.Priority != b.Priority {
				return escalationRank(a.Priority) < escalationRank(b.Priority)
			}
			if a.Reasons[0].Count != b.Reasons[0].Count {
				return a.Reasons[0].Count > b.Reasons[0].Count
			}
			if a.Requests != b.Requests {
				return a.Requests > b.Requests
			}
			return a.Code < b.Code
		})
		s.Total = len(s.Items)
		if s.Total > 0 {
			out.Status = "review_available"
		}
		if s.Total > EscalationLimit {
			s.Omitted = s.Total - EscalationLimit
			s.Items = s.Items[:EscalationLimit]
		}
		out.Sources = append(out.Sources, s)
	}
	return out
}
