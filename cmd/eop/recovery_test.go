package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func recoveryCase(rule string, n time.Time) (DiagnosticIncident, Device) {
	v := DiagnosticIncident{ID: uuid(), Rule: rule, Source: sourceFixture, Status: "investigating", OpenedAt: n.Add(-time.Hour), RootCause: "unknown"}
	v, code := transitionLifecycle(v, LifecycleRequest{0, "record_action", "synthetic corrective action"}, n)
	if code != 200 {
		panic("fixture transition")
	}
	return v, Device{ID: uuid()}
}
func observeAt(v DiagnosticIncident, d Device, at, received time.Time, source string, events []ReliabilityEvent, truncated bool) DiagnosticIncident {
	s := ReliabilitySnapshot{DeviceID: d.ID, Source: source, CollectedAt: at, Events: events, Truncated: truncated}
	if v.Rule == "REL-003" {
		d.Application = &StoredApplication{ApplicationSnapshot(s), received}
	} else {
		d.Reliability = &StoredReliability{s, received}
	}
	return observeRecovery(v, d, received)
}
func TestRecoveryQuietWindow(t *testing.T) {
	n := time.Now().UTC()
	v, d := recoveryCase("REL-002", n)
	original := v
	for i := 1; i <= 7; i++ {
		at := n.Add(time.Duration(i) * 5 * time.Minute)
		v = observeAt(v, d, at, at, sourceFixture, nil, false)
		if i < 7 && v.Recovery.Status != "observing" {
			t.Fatal(v.Recovery)
		}
	}
	if v.Recovery.Status != "quiet_window_observed" || v.Status != "awaiting_verification" || v.ClosedAt != nil || v.RootCause != "unknown" || original.Recovery.Samples != 0 || v.Revision != 1 {
		t.Fatal(v)
	}
	if recoveryView(v, d, n.Add(46*time.Minute)) != "stale_observations" {
		t.Fatal("stale quiet window")
	}
	if recoveryView(v, Device{Disabled: true}, n.Add(35*time.Minute)) != "device_disabled" {
		t.Fatal("disabled")
	}
}
func TestRecoveryQualityAndReplay(t *testing.T) {
	n := time.Now().UTC()
	v, d := recoveryCase("REL-003", n)
	at := n.Add(5 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, nil, false)
	v = observeAt(v, d, at, at, sourceFixture, nil, false)
	if v.Recovery.Samples != 1 {
		t.Fatal("duplicate")
	}
	at = n.Add(20 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, nil, false)
	if v.Recovery.Samples != 1 || !v.Recovery.FirstAt.Equal(at) {
		t.Fatal("gap did not reset", v.Recovery)
	}
	for i, x := range []struct {
		source    string
		truncated bool
		lag       time.Duration
		events    []ReliabilityEvent
	}{{sourceFixture, true, 0, nil}, {sourceApplication, false, 0, nil}, {sourceFixture, false, 3 * time.Minute, nil}, {sourceFixture, false, -time.Minute, nil}, {sourceFixture, false, 0, make([]ReliabilityEvent, eventLimit)}} {
		received := n.Add(time.Duration(25+i*5) * time.Minute)
		v = observeAt(v, d, received.Add(-x.lag), received, x.source, x.events, x.truncated)
		if v.Recovery.Status != "insufficient_evidence" || v.Recovery.Samples != 0 {
			t.Fatal(i, v.Recovery)
		}
	}
}
func TestRecoveryRecurrenceAndNewAction(t *testing.T) {
	n := time.Now().UTC()
	v, d := recoveryCase("REL-003", n)
	e := ReliabilityEvent{Provider: "Application Error", EventID: 1000, RecordID: 5, At: n.Add(-time.Second)}
	at := n.Add(5 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, []ReliabilityEvent{e}, false)
	if v.Recovery.Status != "observing" {
		t.Fatal(v.Recovery)
	}
	e.At = n.Add(time.Minute)
	at = n.Add(10 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, []ReliabilityEvent{e}, true)
	if v.Recovery.Status != "recurrence_observed" || v.Recovery.Recurrence.RecordID != 5 {
		t.Fatal(v.Recovery)
	}
	at = n.Add(15 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, nil, false)
	if v.Recovery.Status != "recurrence_observed" {
		t.Fatal("latch lost")
	}
	v, code := transitionLifecycle(v, LifecycleRequest{1, "resume_investigation", "review recurrence"}, at)
	if code != 200 {
		t.Fatal(code)
	}
	v, code = transitionLifecycle(v, LifecycleRequest{2, "record_action", "second action"}, at)
	if code != 200 || v.Recovery.ActionRevision != 3 || v.Recovery.Recurrence != nil || v.Recovery.Samples != 0 {
		t.Fatal(v)
	}
}
func TestRecoveryAuthenticatedIngestion(t *testing.T) {
	dir, _, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	n := time.Now().UTC()
	status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, repeatedRestart(out.DeviceID, n)), 200)
	st, err := loadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v := st.s.Devices[out.DeviceID].DiagnosticIncidents[0]
	pw, err := read(dir, "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	url := s.URL + "/lab/diagnostic-incidents/" + out.DeviceID + "/" + v.ID + "/lifecycle"
	for i, a := range []string{"acknowledge", "investigate", "record_action"} {
		req, _ := http.NewRequest("POST", url, bytes.NewReader(j(t, LifecycleRequest{i, a, "synthetic note"})))
		req.Header.Set("Content-Type", "application/json")
		req.SetBasicAuth("lab-admin", string(pw))
		res, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.StatusCode)
		}
	}
	s1 := ReliabilitySnapshot{DeviceID: out.DeviceID, Source: sourceFixture, CollectedAt: time.Now().UTC(), Events: []ReliabilityEvent{}}
	status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, s1), 200)
	st, err = loadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	v = st.s.Devices[out.DeviceID].DiagnosticIncidents[0]
	if v.Recovery == nil || v.Recovery.Samples != 1 || v.Recovery.Status != "observing" || v.Status != "awaiting_verification" {
		t.Fatal(v)
	}
	status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, s1), 409)
	r, _ := http.NewRequest("GET", s.URL+"/lab/diagnostic-incidents", nil)
	r.SetBasicAuth("lab-admin", string(pw))
	res, err := c.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var views []DiagnosticIncidentView
	if err = json.NewDecoder(res.Body).Decode(&views); err != nil || res.StatusCode != 200 || len(views) != 1 || views[0].RecoveryState != "observing" {
		t.Fatal(err, views)
	}
}

func TestRecoveryRequiresServerElapsedTime(t *testing.T) {
	n := time.Now().UTC()
	v, d := recoveryCase("REL-002", n)
	for i := 0; i < 7; i++ {
		at := n.Add(time.Duration(5+i*5) * time.Minute)
		received := at
		if i == 0 {
			received = at.Add(2 * time.Minute)
		}
		v = observeAt(v, d, at, received, sourceFixture, nil, false)
	}
	if v.Recovery.Status != "observing" {
		t.Fatal("client clock alone advanced window", v.Recovery)
	}
	at := n.Add(40 * time.Minute)
	v = observeAt(v, d, at, at, sourceFixture, nil, false)
	if v.Recovery.Status != "quiet_window_observed" {
		t.Fatal(v.Recovery)
	}
}
