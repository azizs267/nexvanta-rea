package restartknowledge

import "sort"

const RecommendationLimit = 8

type Attempt struct {
	Revision int
	Outcome string
	Comparison string
	Matches []Signature
}

type Recommendation struct {
	Kind string `json:"kind"`
	ActionRevision int `json:"action_revision"`
	Matches []Signature `json:"matching_observations"`
	Check string `json:"check"`
}

type Recommendations struct {
	Status string `json:"status"`
	Total int `json:"total"`
	Truncated bool `json:"truncated"`
	Checks []Recommendation `json:"checks"`
}

// Recommend produces evidence collection checks only. The caller supplies
// validated same-endpoint, same-source maintenance history and comparisons.
func Recommend(historyStatus string, attempts []Attempt) Recommendations {
	out := Recommendations{Status: "history_unavailable", Checks: []Recommendation{}}
	if historyStatus != "retained_rule_history" { return out }
	out.Status = "invalid_input"
	if len(attempts) == 0 || len(attempts) > MaxSignatures { return out }
	seen := map[int]bool{}
	for _, a := range attempts {
		if a.Revision < 1 || a.Revision > 32 || seen[a.Revision] || !Valid(a.Matches) { return out }
		seen[a.Revision] = true
		switch a.Outcome {
		case "signal_persists", "no_current_signal_unverified", "evidence_unavailable", "awaiting_post_action_observation", "awaiting_post_action_window", "insufficient_post_action_coverage":
		default: return out
		}
		switch a.Comparison {
		case "later_same_numeric_code_observed":
			if len(a.Matches) == 0 { return out }
		case "record_identity_overlap_unresolved", "comparison_unavailable", "baseline_unavailable", "no_matching_observation_unverified":
			if len(a.Matches) != 0 { return out }
		default: return out
		}
	}
	ordered := append([]Attempt{}, attempts...)
	sort.Slice(ordered, func(i,j int) bool { return ordered[i].Revision > ordered[j].Revision })
	lanes := [3][]Recommendation{}
	for _, a := range ordered {
		r := Recommendation{ActionRevision:a.Revision, Matches:[]Signature{}}
		switch a.Comparison {
		case "record_identity_overlap_unresolved":
			r.Kind = "resolve_record_identity"
			r.Check = "Verify System log identity and retention before comparing failure signatures."
			lanes[0] = append(lanes[0], r)
		case "later_same_numeric_code_observed":
			r.Kind = "compare_failure_evidence"
			r.Check = "Compare authorized earlier and later crash evidence and reported maintenance records; numeric stop-code equality does not establish cause or repair effectiveness."
			if a.Outcome == "no_current_signal_unverified" {
				r.Check += " Review the earlier unverified no-signal observation and its coverage."
			}
			for _, s := range a.Matches { s.EvidenceRecords = append([]uint64{},s.EvidenceRecords...); r.Matches = append(r.Matches,s) }
			lanes[1] = append(lanes[1],r)
		default:
			if a.Comparison == "baseline_unavailable" || a.Comparison == "comparison_unavailable" || (a.Outcome != "signal_persists" && a.Outcome != "no_current_signal_unverified") {
				r.Kind = "obtain_missing_evidence"
				r.Check = "Review missing baseline or post-action coverage; do not infer recovery from absent matching evidence."
				lanes[2] = append(lanes[2],r)
			}
		}
	}
	for _, lane := range lanes { out.Checks = append(out.Checks,lane...) }
	out.Status = "review_available"
	out.Total = len(out.Checks)
	if out.Total == 0 { out.Status = "no_additional_checks" }
	if out.Total > RecommendationLimit { out.Truncated = true; out.Checks = out.Checks[:RecommendationLimit] }
	return out
}
