package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func repeatedRestart(id string, n time.Time) ReliabilitySnapshot {
	a, b := n.Add(-4*time.Hour), n.Add(-time.Hour)
	return ReliabilitySnapshot{id, sourceFixture, n, []ReliabilityEvent{boot(1, a), unclean(2, a), ce("EventLog", 6008, 3, a), boot(4, b), unclean(5, b)}, false}
}
func TestDiagnosticIncidentBothStreams(t *testing.T) {
	dir, _, server, c, tok := lab(t)
	out, dc, _ := device(t, dir, server, c, tok)
	n := time.Now().UTC()
	id := out.DeviceID
	r := repeatedRestart(id, n)
	a := applicationInput(t, id, n)
	status(t, c, server.URL+"/lab/agent/reliability", "", j(t, r), 401)
	status(t, dc, server.URL+"/lab/agent/reliability", "", j(t, r), 200)
	status(t, dc, server.URL+"/lab/agent/application", "", j(t, a), 200)
	r.CollectedAt = n.Add(time.Millisecond)
	a.CollectedAt = r.CollectedAt
	status(t, dc, server.URL+"/lab/agent/reliability", "", j(t, r), 200)
	status(t, dc, server.URL+"/lab/agent/application", "", j(t, a), 200)
	s, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d := s.s.Devices[id]
	if len(d.DiagnosticIncidents) != 2 || len(s.s.Notifications) != 2 {
		t.Fatal(d.DiagnosticIncidents, s.s.Notifications)
	}
	for i, v := range d.DiagnosticIncidents {
		if v.RootCause != "unknown" || v.Status != "open" || v.Source != sourceFixture || s.s.Notifications[i].IncidentID != v.ID || s.s.Notifications[i].Rule != v.Rule {
			t.Fatal(v)
		}
	}
	if len(d.DiagnosticIncidents[0].Evidence) != 5 || len(d.DiagnosticIncidents[1].Evidence) != 2 {
		t.Fatal("evidence grouping")
	}
	// Clear rolling snapshot, not the incident or its evidence.
	r.CollectedAt = n.Add(2 * time.Millisecond)
	r.Events = []ReliabilityEvent{}
	status(t, dc, server.URL+"/lab/agent/reliability", "", j(t, r), 200)
	s, e = loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d = s.s.Devices[id]
	if len(d.DiagnosticIncidents) != 2 || len(d.DiagnosticIncidents[0].Evidence) != 5 || len(s.s.Notifications) != 2 {
		t.Fatal("lost opening evidence")
	}
	views := diagnosticViews(s.s.Devices, time.Now().UTC().Add(time.Second))
	for _, v := range views {
		if v.Rule == "REL-002" && v.EvidenceState != "pattern_not_currently_supported" {
			t.Fatal(v)
		}
	}
	res, e := c.Get(server.URL + "/lab/diagnostic-incidents")
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
	pw, e := read(dir, "admin-password")
	if e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", server.URL+"/lab/diagnostic-incidents", nil)
	req.SetBasicAuth("lab-admin", string(pw))
	res, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var got []DiagnosticIncidentView
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&got) != nil || len(got) != 2 || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal(res.StatusCode, got)
	}
}
func TestDiagnosticIncidentQuality(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	for _, kind := range []string{"stale", "truncated", "future", "unanchored", "conflicting"} {
		t.Run(kind, func(t *testing.T) {
			r := repeatedRestart(id, n)
			switch kind {
			case "stale":
				r.CollectedAt = n.Add(-time.Hour)
			case "truncated":
				r.Truncated = true
			case "future":
				r.CollectedAt = n.Add(time.Minute)
			case "unanchored":
				r.Events = r.Events[1:3]
			case "conflicting":
				r.Events = append(r.Events, intent(6, r.Events[0].At.Add(-time.Minute)))
			}
			d := Device{ID: id, Reliability: &StoredReliability{r, n}}
			s := State{}
			if e := evaluateDiagnosticIncident(&s, &d, "restart", n); e != nil || len(d.DiagnosticIncidents) != 0 || len(s.Notifications) != 0 {
				t.Fatal(kind, e, d)
			}
		})
	}
	a := applicationInput(t, id, n)
	a.Truncated = true
	d := Device{ID: id, Application: &StoredApplication{a, n}}
	s := State{}
	if e := evaluateDiagnosticIncident(&s, &d, "application", n); e != nil || len(s.Notifications) != 0 {
		t.Fatal(e)
	}
	a.Truncated = false
	a.Events[1].Exception = "c0000006"
	d.Application = &StoredApplication{a, n}
	if e := evaluateDiagnosticIncident(&s, &d, "application", n); e != nil || len(s.Notifications) != 0 {
		t.Fatal(e)
	}
}
func TestDiagnosticIncidentSourceIsolation(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	r := repeatedRestart(id, n)
	d := Device{ID: id, Reliability: &StoredReliability{r, n}}
	s := State{}
	if e := evaluateDiagnosticIncident(&s, &d, "restart", n); e != nil {
		t.Fatal(e)
	}
	r.Source = sourceWindows
	d.Reliability = &StoredReliability{r, n}
	if e := evaluateDiagnosticIncident(&s, &d, "restart", n); e != nil {
		t.Fatal(e)
	}
	if len(d.DiagnosticIncidents) != 2 || len(s.Notifications) != 2 {
		t.Fatal("source conflation")
	}
	for _, v := range diagnosticViews(map[string]Device{id: d}, n) {
		if v.Source == sourceFixture && v.EvidenceState != "different_source" {
			t.Fatal(v)
		}
	}
}
func TestDiagnosticIncidentOutboxAtomic(t *testing.T) {
	dir, a, server, c, tok := lab(t)
	out, dc, _ := device(t, dir, server, c, tok)
	a.s.mu.Lock()
	s := clone(a.s.s)
	s.Notifications = make([]Notification, notificationLimit)
	for i := range s.Notifications {
		s.Notifications[i] = Notification{ID: uuid(), Status: "pending"}
	}
	e := a.s.save(s)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	r := repeatedRestart(out.DeviceID, time.Now().UTC())
	status(t, dc, server.URL+"/lab/agent/reliability", "", j(t, r), 503)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d := restored.s.Devices[out.DeviceID]
	if d.Reliability != nil || len(d.DiagnosticIncidents) != 0 || len(restored.s.Notifications) != notificationLimit {
		t.Fatal("partial commit")
	}
}
func TestDiagnosticNotificationDelivery(t *testing.T) {
	n := time.Now().UTC()
	s := notifyStore(t, n)
	d := Device{ID: uuid()}
	d.Reliability = &StoredReliability{repeatedRestart(d.ID, n), n}
	next := clone(s.s)
	next.Notifications = nil
	if e := evaluateDiagnosticIncident(&next, &d, "restart", n); e != nil {
		t.Fatal(e)
	}
	next.Devices[d.ID] = d
	if e := s.save(next); e != nil {
		t.Fatal(e)
	}
	s, e := loadStore(s.dir)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["rule"] != "REL-002" || body["source"] != sourceFixture || body["usage_bp"] != nil || body["forecast_status"] != nil || body["opening_evidence"] != nil || r.Header.Get("Idempotency-Key") != next.Notifications[0].ID {
			t.Error(body)
		}
		if calls == 1 {
			w.WriteHeader(503)
		} else {
			w.WriteHeader(204)
		}
	}))
	defer receiver.Close()
	target := receiver.URL + "/notifications"
	c, e := notificationClient(target)
	if e != nil {
		t.Fatal(e)
	}
	if ok, e := deliverOne(context.Background(), s, c, target, n); !ok || e != nil {
		t.Fatal(ok, e)
	}
	s, e = loadStore(s.dir)
	if e != nil {
		t.Fatal(e)
	}
	if ok, e := deliverOne(context.Background(), s, c, target, n.Add(5*time.Second)); !ok || e != nil {
		t.Fatal(ok, e)
	}
	if calls != 2 || s.s.Notifications[0].Status != "delivered" {
		t.Fatal(calls, s.s.Notifications)
	}
}
