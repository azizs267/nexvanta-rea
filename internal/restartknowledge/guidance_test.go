package restartknowledge

import (
	"strings"
	"testing"
)

func TestAssistantChecks(t *testing.T) {
	kinds := []string{"obtain_missing_evidence", "compare_failure_evidence", "resolve_record_identity", "compare_failure_evidence"}
	r := AssistantChecks(false, "review_available", kinds)
	if len(r) != 3 || r[0].Kind != "resolve_record_identity" || r[1].Kind != "compare_failure_evidence" || r[2].Kind != "obtain_missing_evidence" {
		t.Fatal(r)
	}
	if !strings.Contains(r[1].Fact, "unknown") {
		t.Fatal(r[1])
	}
	if r := AssistantChecks(true, "review_available", kinds); len(r) != 1 || r[0].Kind != "resolve_association" {
		t.Fatal(r)
	}
	for _, status := range []string{"history_unavailable", "invalid_input", "no_additional_checks", ""} {
		if r := AssistantChecks(false, status, kinds); len(r) != 0 {
			t.Fatal(r)
		}
	}
	if r := AssistantChecks(false, "review_available", append(kinds, "secret-path")); len(r) != 0 {
		t.Fatal(r)
	}
	if r := AssistantChecks(false, "review_available", make([]string, 9)); len(r) != 0 {
		t.Fatal(r)
	}
}
