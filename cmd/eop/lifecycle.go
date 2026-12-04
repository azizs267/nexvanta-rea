package main

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const lifecycleLimit = 32
const diagnosticEpisodeLimit = 64

type LifecycleEntry struct {
	Revision int       `json:"revision"`
	Action   string    `json:"action"`
	Actor    string    `json:"actor"`
	Note     string    `json:"note"`
	At       time.Time `json:"at"`
}
type LifecycleRequest struct {
	ExpectedRevision int    `json:"expected_revision"`
	Action           string `json:"action"`
	Note             string `json:"note"`
}

func validLifecycleNote(s string) bool {
	if !utf8.ValidString(s) || len(s) > 512 || strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// Only the authenticated lab administrator can mutate a diagnostic episode.
// A note is an operator assertion, never machine-verified remediation evidence.
func transitionLifecycle(v DiagnosticIncident, req LifecycleRequest, now time.Time) (DiagnosticIncident, int) {
	if req.ExpectedRevision < 0 || !validLifecycleNote(req.Note) {
		return v, 400
	}
	if req.ExpectedRevision != v.Revision {
		return v, 409
	}
	if len(v.Lifecycle) >= lifecycleLimit {
		return v, 409
	}
	next := ""
	switch req.Action {
	case "acknowledge":
		if v.Status == "open" {
			next = "acknowledged"
		}
	case "investigate":
		if v.Status == "acknowledged" {
			next = "investigating"
		}
	case "record_action":
		if v.Status == "investigating" {
			next = "awaiting_verification"
		}
	case "resume_investigation":
		if v.Status == "awaiting_verification" {
			next = "investigating"
		}
	case "close_unverified":
		if v.Status == "awaiting_verification" {
			next = "closed_unverified"
		}
	default:
		return v, 400
	}
	if next == "" || now.Before(v.OpenedAt) || (len(v.Lifecycle) > 0 && now.Before(v.Lifecycle[len(v.Lifecycle)-1].At)) {
		return v, 409
	}
	v.Status = next
	v.Revision++
	v.Lifecycle = append(append([]LifecycleEntry(nil), v.Lifecycle...), LifecycleEntry{v.Revision, req.Action, "lab-admin", strings.TrimSpace(req.Note), now})
	if req.Action == "record_action" {
		v.Recovery = &RecoveryObservation{ActionRevision: v.Revision, ActionAt: now, Status: "awaiting_observations"}
	}
	if next == "closed_unverified" {
		v.ClosedAt = &now
	}
	return v, 200
}

func (a *app) changeDiagnosticLifecycle(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	// CLI/API only: reject browser-origin mutations as well as non-JSON bodies.
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		fail(w, 403, "browser mutation not supported")
		return
	}
	var req LifecycleRequest
	if !decode(w, r, &req) {
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	d, ok := a.s.s.Devices[r.PathValue("device")]
	if !ok {
		fail(w, 404, "device not found")
		return
	}
	for i, v := range d.DiagnosticIncidents {
		if v.ID != r.PathValue("incident") {
			continue
		}
		updated, code := transitionLifecycle(v, req, time.Now().UTC())
		if code != 200 {
			fail(w, code, "invalid or conflicting lifecycle transition")
			return
		}
		n := clone(a.s.s)
		d.DiagnosticIncidents = append([]DiagnosticIncident(nil), d.DiagnosticIncidents...)
		d.DiagnosticIncidents[i] = updated
		n.Devices[d.ID] = d
		if err := a.s.save(n); err != nil {
			fail(w, 503, "lifecycle state unavailable")
			return
		}
		jsonOut(w, 200, updated)
		return
	}
	fail(w, 404, "incident not found")
}
