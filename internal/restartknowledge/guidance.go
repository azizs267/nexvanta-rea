package restartknowledge

// AssistantCheck contains fixed, minimized text suitable for the local
// assistant and its existing governed index-only planner. It has no IDs,
// action timestamps, stop codes, raw event fields or arbitrary text.
type AssistantCheck struct {
	Kind  string
	Fact  string
	Check string
}

// AssistantChecks projects the already validated report into a bounded
// allowlist. Association uncertainty takes precedence over history.
func AssistantChecks(associationUnresolved bool, historyStatus string, kinds []string) []AssistantCheck {
	out := []AssistantCheck{}
	if associationUnresolved {
		return append(out, AssistantCheck{"resolve_association", "Restart event association is unresolved; historical signature comparison is not used.", "Verify boot boundaries and System event identity before interpreting failure evidence."})
	}
	if historyStatus != "review_available" || len(kinds) > 8 {
		return out
	}
	seen := map[string]bool{}
	for _, k := range kinds {
		switch k {
		case "resolve_record_identity", "compare_failure_evidence", "obtain_missing_evidence":
			seen[k] = true
		default:
			return []AssistantCheck{}
		}
	}
	if seen["resolve_record_identity"] {
		out = append(out, AssistantCheck{"resolve_record_identity", "A historical comparison has overlapping event identity; that comparison remains unresolved.", "Verify System log identity and retention before comparing the affected historical evidence."})
	}
	if seen["compare_failure_evidence"] {
		out = append(out, AssistantCheck{"compare_failure_evidence", "A later observation has the same numeric stop code as a retained maintenance baseline; cause and repair effectiveness are unknown.", "Compare authorized earlier and later crash evidence with the reported maintenance history."})
	}
	if seen["obtain_missing_evidence"] {
		out = append(out, AssistantCheck{"obtain_missing_evidence", "A retained maintenance attempt lacks sufficient comparable evidence; recovery is not established.", "Obtain the missing baseline or fresh post-action coverage before interpreting the outcome."})
	}
	return out
}
