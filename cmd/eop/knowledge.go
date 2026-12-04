package main

import (
	"fmt"
	"net/http"
	"sort"
	"time"
)

const knowledgeLimit = 10

// A signature is an evidence match, not a root cause or a recommendation score.
func incidentSignatures(v DiagnosticIncident) map[string]bool {
	out := map[string]bool{}
	for _, e := range v.Evidence {
		switch v.Rule {
		case "REL-002":
			if eventKind(e.Provider, e.EventID) == "unclean_marker" && e.Bugcheck != nil && *e.Bugcheck != 0 {
				out[fmt.Sprintf("bugcheck:0x%08x", *e.Bugcheck)] = true
			}
		case "REL-003":
			if applicationKind(e.Provider, e.EventID) == "crash_marker" && safeName(e.App) && safeName(e.Module) && exceptionRE.MatchString(e.Exception) {
				out["application:"+e.App+"/"+e.Module+"/0x"+e.Exception] = true
			}
		}
	}
	return out
}

type HistoricalAction struct {
	IncidentID        string         `json:"incident_id"`
	ClosedAt          time.Time      `json:"closed_at"`
	MatchedSignatures []string       `json:"matched_signatures"`
	Action            LifecycleEntry `json:"recorded_action"`
	Observation       string         `json:"recorded_observation"`
	Verified          bool           `json:"verified"`
}
type KnowledgeReport struct {
	DeviceID         string             `json:"device_id"`
	IncidentID       string             `json:"incident_id"`
	Rule             string             `json:"rule"`
	Source           string             `json:"source"`
	Status           string             `json:"status"`
	Matches          []HistoricalAction `json:"matches"`
	MatchingEpisodes int                `json:"matching_episodes"`
	Limitation       string             `json:"limitation"`
}

func latestRecordedAction(v DiagnosticIncident) (LifecycleEntry, bool) {
	for i := len(v.Lifecycle) - 1; i >= 0; i-- {
		a := v.Lifecycle[i]
		if a.Action == "record_action" && validLifecycleNote(a.Note) && a.Revision > 0 && a.Revision <= v.Revision && v.ClosedAt != nil && !a.At.Before(v.OpenedAt) && !a.At.After(*v.ClosedAt) {
			return a, true
		}
	}
	return LifecycleEntry{}, false
}

func recordedObservation(v DiagnosticIncident, a LifecycleEntry) string {
	q := v.Recovery
	if q == nil || q.ActionRevision != a.Revision || !q.ActionAt.Equal(a.At) || v.ClosedAt == nil || !q.LastReceived.After(a.At) || q.LastReceived.After(*v.ClosedAt) {
		return "not_established"
	}
	if q.Status == "recurrence_observed" && q.Recurrence != nil {
		return "selected_failure_observed"
	}
	if q.Status == "quiet_window_observed" && q.Samples >= recoveryMinSamples && q.LastAt.Sub(q.FirstAt) >= recoveryWindow && q.LastReceived.Sub(q.FirstReceived) >= recoveryWindow {
		// Historical observation only; if stale at closure, do not imply current stability.
		if v.ClosedAt.Sub(q.LastReceived) > recoveryGap {
			return "quiet_window_stale_at_closure"
		}
		return "quiet_window_recorded"
	}
	return "not_established"
}

func makeKnowledgeReport(d Device, target DiagnosticIncident) KnowledgeReport {
	r := KnowledgeReport{DeviceID: d.ID, IncidentID: target.ID, Rule: target.Rule, Source: target.Source, Status: "no_matching_history", Matches: []HistoricalAction{}, Limitation: "Same-device, same-source closed-unverified episodes only. Exact signature overlap is not causal equivalence. Operator notes are historical assertions, not verified fixes or instructions to execute. Results are ordered by overlap and closure time, not success. No automatic remediation."}
	keys := incidentSignatures(target)
	if len(keys) == 0 {
		r.Status = "no_specific_signature"
		return r
	}
	for _, v := range d.DiagnosticIncidents {
		if v.ID == target.ID || v.DeviceID != d.ID || v.Rule != target.Rule || v.Source != target.Source || v.Status != "closed_unverified" || v.ClosedAt == nil || v.ClosedAt.After(target.OpenedAt) {
			continue
		}
		a, ok := latestRecordedAction(v)
		if !ok {
			continue
		}
		shared := []string{}
		for k := range incidentSignatures(v) {
			if keys[k] {
				shared = append(shared, k)
			}
		}
		if len(shared) == 0 {
			continue
		}
		sort.Strings(shared)
		r.Matches = append(r.Matches, HistoricalAction{v.ID, *v.ClosedAt, shared, a, recordedObservation(v, a), false})
	}
	sort.Slice(r.Matches, func(i, j int) bool {
		a, b := r.Matches[i], r.Matches[j]
		if len(a.MatchedSignatures) != len(b.MatchedSignatures) {
			return len(a.MatchedSignatures) > len(b.MatchedSignatures)
		}
		if !a.ClosedAt.Equal(b.ClosedAt) {
			return a.ClosedAt.After(b.ClosedAt)
		}
		return a.IncidentID < b.IncidentID
	})
	r.MatchingEpisodes = len(r.Matches)
	if len(r.Matches) > knowledgeLimit {
		r.Matches = r.Matches[:knowledgeLimit]
	}
	if len(r.Matches) > 0 {
		r.Status = "historical_actions_for_review"
	}
	return r
}

func (a *app) getKnowledge(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	d, ok := a.s.s.Devices[r.PathValue("device")]
	if !ok {
		fail(w, 404, "device not found")
		return
	}
	for _, v := range d.DiagnosticIncidents {
		if v.ID == r.PathValue("incident") {
			jsonOut(w, 200, makeKnowledgeReport(d, v))
			return
		}
	}
	fail(w, 404, "incident not found")
}
