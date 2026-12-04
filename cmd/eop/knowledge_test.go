package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func knowledgeCrash(at time.Time, module string) ReliabilityEvent {
	return ReliabilityEvent{Provider: "Application Error", EventID: 1000, RecordID: 1, At: at, App: "demoerp.exe", Module: module, Exception: "c0000005"}
}
func knowledgeEpisode(id, device string, closed time.Time, evs ...ReliabilityEvent) DiagnosticIncident {
	a := closed.Add(-time.Hour)
	return DiagnosticIncident{ID: id, DeviceID: device, Rule: "REL-003", Source: sourceFixture, Status: "closed_unverified", OpenedAt: a.Add(-time.Hour), ClosedAt: &closed, Revision: 4, Evidence: evs, Lifecycle: []LifecycleEntry{{Revision: 3, Action: "record_action", Actor: "lab-admin", Note: "Synthetic historical action", At: a}}}
}
func TestKnowledgeExactMatchAndScope(t *testing.T) {
	n := time.Now().UTC()
	d := Device{ID: "device"}
	e := knowledgeCrash(n, "demo.dll")
	target := DiagnosticIncident{ID: "target", DeviceID: d.ID, Rule: "REL-003", Source: sourceFixture, OpenedAt: n, Evidence: []ReliabilityEvent{e, e}}
	past := knowledgeEpisode("past", d.ID, n.Add(-time.Hour), e, e)
	wrongModule := knowledgeEpisode("wrong-module", d.ID, n.Add(-time.Hour), knowledgeCrash(n, "other.dll"))
	wrongDevice := past
	wrongDevice.ID = "wrong-device"
	wrongDevice.DeviceID = "other"
	wrongSource := past
	wrongSource.ID = "wrong-source"
	wrongSource.Source = sourceApplication
	wrongRule := past
	wrongRule.ID = "wrong-rule"
	wrongRule.Rule = "REL-002"
	active := past
	active.ID = "active"
	active.Status = "investigating"
	later := knowledgeEpisode("later", d.ID, n.Add(time.Hour), e)
	noAction := past
	noAction.ID = "no-action"
	noAction.Lifecycle = nil
	d.DiagnosticIncidents = []DiagnosticIncident{target, past, wrongModule, wrongDevice, wrongSource, wrongRule, active, later, noAction}
	r := makeKnowledgeReport(d, target)
	if r.Status != "historical_actions_for_review" || r.MatchingEpisodes != 1 || len(r.Matches) != 1 || r.Matches[0].IncidentID != "past" || len(r.Matches[0].MatchedSignatures) != 1 || r.Matches[0].Verified || r.Matches[0].Observation != "not_established" {
		t.Fatalf("%+v", r)
	}
}
func TestKnowledgeSpecificBugcheckOnly(t *testing.T) {
	n := time.Now().UTC()
	d := Device{ID: "device"}
	code := uint32(159)
	zero := uint32(0)
	target := DiagnosticIncident{ID: "target", DeviceID: d.ID, Rule: "REL-002", Source: sourceFixture, OpenedAt: n, Evidence: []ReliabilityEvent{{Provider: "Microsoft-Windows-Kernel-Power", EventID: 41, Bugcheck: &zero}}}
	if r := makeKnowledgeReport(d, target); r.Status != "no_specific_signature" {
		t.Fatal(r)
	}
	target.Evidence[0].Bugcheck = &code
	p := knowledgeEpisode("past", d.ID, n.Add(-time.Hour), target.Evidence[0])
	p.Rule = "REL-002"
	wrong := p
	wrong.ID = "wrong"
	wrong.Evidence = []ReliabilityEvent{{Provider: "other", EventID: 41, Bugcheck: &code}}
	d.DiagnosticIncidents = []DiagnosticIncident{p, wrong}
	r := makeKnowledgeReport(d, target)
	if len(r.Matches) != 1 || r.Matches[0].MatchedSignatures[0] != "bugcheck:0x0000009f" {
		t.Fatal(r)
	}
}
func TestKnowledgeObservationNeverVerified(t *testing.T) {
	n := time.Now().UTC()
	p := knowledgeEpisode("past", "d", n, knowledgeCrash(n, "demo.dll"))
	a := p.Lifecycle[0]
	first := n.Add(-35 * time.Minute)
	last := n.Add(-5 * time.Minute)
	p.Recovery = &RecoveryObservation{ActionRevision: a.Revision, ActionAt: a.At, Status: "quiet_window_observed", FirstAt: first, LastAt: last, FirstReceived: first, LastReceived: last, Samples: 7}
	if s := recordedObservation(p, a); s != "quiet_window_recorded" {
		t.Fatal(s)
	}
	p.Recovery.LastReceived = n.Add(-11 * time.Minute)
	p.Recovery.FirstReceived = n.Add(-41 * time.Minute)
	if s := recordedObservation(p, a); s != "quiet_window_stale_at_closure" {
		t.Fatal(s)
	}
	p.Recovery.Status = "recurrence_observed"
	e := knowledgeCrash(last, "demo.dll")
	p.Recovery.Recurrence = &e
	if s := recordedObservation(p, a); s != "selected_failure_observed" {
		t.Fatal(s)
	}
	p.Recovery.ActionRevision--
	if s := recordedObservation(p, a); s != "not_established" {
		t.Fatal(s)
	}
}
func TestKnowledgeBoundedDeterministicRanking(t *testing.T) {
	n := time.Now().UTC()
	d := Device{ID: "d"}
	e, f := knowledgeCrash(n, "demo.dll"), knowledgeCrash(n, "other.dll")
	target := DiagnosticIncident{ID: "target", DeviceID: d.ID, Rule: "REL-003", Source: sourceFixture, OpenedAt: n, Evidence: []ReliabilityEvent{e, f}}
	for i := 0; i < 15; i++ {
		d.DiagnosticIncidents = append(d.DiagnosticIncidents, knowledgeEpisode(fmt.Sprintf("%02d", i), d.ID, n.Add(-time.Duration(i+1)*time.Minute), e))
	}
	d.DiagnosticIncidents = append(d.DiagnosticIncidents, knowledgeEpisode("two", d.ID, n.Add(-time.Hour), e, f))
	r := makeKnowledgeReport(d, target)
	if r.MatchingEpisodes != 16 || len(r.Matches) != knowledgeLimit || r.Matches[0].IncidentID != "two" || r.Matches[1].IncidentID != "00" {
		t.Fatal(r)
	}
}
func TestKnowledgeAuthenticatedHistoricalRead(t *testing.T) {
	dir, a, s, c, token := lab(t)
	out, _, _ := device(t, dir, s, c, token)
	n := time.Now().UTC()
	e := knowledgeCrash(n, "demo.dll")
	past := knowledgeEpisode("past", out.DeviceID, n.Add(-time.Hour), e)
	target := DiagnosticIncident{ID: "target", DeviceID: out.DeviceID, Rule: "REL-003", Source: sourceFixture, OpenedAt: n, Status: "open", Evidence: []ReliabilityEvent{e}}
	a.s.mu.Lock()
	st := clone(a.s.s)
	d := st.Devices[out.DeviceID]
	d.DiagnosticIncidents = []DiagnosticIncident{past, target}
	st.Devices[d.ID] = d
	err := a.s.save(st)
	a.s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	pw, err := read(dir, "admin-password")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []struct {
		id   string
		auth bool
		want int
	}{{"target", false, 401}, {"missing", true, 404}, {"target", true, 200}} {
		req, _ := http.NewRequest("GET", s.URL+"/lab/diagnostic-incidents/"+d.ID+"/"+q.id+"/knowledge", nil)
		if q.auth {
			req.SetBasicAuth("lab-admin", string(pw))
		}
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != q.want || resp.Header.Get("Cache-Control") != "no-store" {
			resp.Body.Close()
			t.Fatal(resp.StatusCode)
		}
		if q.want == 200 {
			var r KnowledgeReport
			if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || len(r.Matches) != 1 || r.Matches[0].Verified {
				resp.Body.Close()
				t.Fatal(r, err)
			}
		}
		resp.Body.Close()
	}
	restored, err := loadStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := makeKnowledgeReport(restored.s.Devices[d.ID], target)
	if len(r.Matches) != 1 {
		t.Fatal(r)
	}
}
