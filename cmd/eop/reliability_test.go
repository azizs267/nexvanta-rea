package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func fixtureXML(now time.Time) []byte {
	var b strings.Builder
	b.WriteString("<Events>")
	for i, v := range []struct {
		p    string
		id   int
		data string
	}{{"Microsoft-Windows-Kernel-Power", 41, `<Data Name="BugcheckCode">159</Data><Data Name="Private">SECRET_FIXTURE_TEXT</Data>`}, {"Microsoft-Windows-Kernel-Power", 41, `<Data Name="BugcheckCode">0</Data>`}, {"EventLog", 6008, ""}, {"Microsoft-Windows-WER-SystemErrorReporting", 1001, ""}, {"OtherProvider", 41, ""}} {
		fmt.Fprintf(&b, `<Event xmlns="http://schemas.microsoft.com/win/2004/08/events/event"><System><Provider Name="%s"/><EventID>%d</EventID><EventRecordID>%d</EventRecordID><TimeCreated SystemTime="%s"/><Channel>System</Channel></System><EventData>%s</EventData></Event>`, v.p, v.id, i+1, now.Add(-time.Duration(i+1)*time.Hour).Format(time.RFC3339Nano), v.data)
	}
	b.WriteString("</Events>")
	return []byte(b.String())
}
func TestReliabilityXMLAndPrivacy(t *testing.T) {
	now := time.Now().UTC()
	ev, tr, e := parseEvents(fixtureXML(now), now)
	if e != nil || tr || len(ev) != 4 {
		t.Fatalf("bad parse %v %v %d", e, tr, len(ev))
	}
	if ev[0].Bugcheck == nil || *ev[0].Bugcheck != 159 {
		t.Fatal("code missing")
	}
	b, _ := json.Marshal(ev)
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("private payload leaked")
	}
}
func TestReliabilityMalformedXML(t *testing.T) {
	for _, x := range []string{"<Events>", "<Other/>", "<!DOCTYPE Events><Events/>", "<Events>unexpected</Events>"} {
		if _, _, e := parseEvents([]byte(x), time.Now()); e == nil {
			t.Fatalf("accepted %s", x)
		}
	}
}
func TestReliabilitySnapshotAuthenticationPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	now := time.Now().UTC()
	ev, tr, e := parseEvents(fixtureXML(now), now)
	if e != nil {
		t.Fatal(e)
	}
	in := ReliabilitySnapshot{out.DeviceID, sourceFixture, now, ev, tr}
	u := s.URL + "/lab/agent/reliability"
	status(t, c, u, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, u, "", j(t, wrong), 403)
	status(t, dc, u, "", j(t, in), 200)
	status(t, dc, u, "", j(t, in), 409)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := makeReport(out.DeviceID, restored.s.Devices[out.DeviceID].Reliability, now)
	if r.Event41Count != 2 || r.State != "repeated_unclean_restart_markers" || r.RootCause != "unknown" || r.Source != sourceFixture {
		t.Fatalf("bad report %+v", r)
	}
	a.s.mu.Lock()
	n := clone(a.s.s)
	d := n.Devices[out.DeviceID]
	d.Disabled = true
	n.Devices[out.DeviceID] = d
	e = a.s.save(n)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	in.CollectedAt = now.Add(time.Second)
	status(t, dc, u, "", j(t, in), 403)
}
func TestReliabilityInvalidSnapshots(t *testing.T) {
	dir, _, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	now := time.Now().UTC()
	ev, _, _ := parseEvents(fixtureXML(now), now)
	for _, change := range []func(*ReliabilitySnapshot){func(i *ReliabilitySnapshot) { i.Source = "fake" }, func(i *ReliabilitySnapshot) { i.Events = append(i.Events, i.Events[0]) }, func(i *ReliabilitySnapshot) { i.Events[0].Provider = "Other" }, func(i *ReliabilitySnapshot) { i.CollectedAt = now.Add(time.Hour) }, func(i *ReliabilitySnapshot) { i.Events = nil }} {
		in := ReliabilitySnapshot{out.DeviceID, sourceFixture, now, append([]ReliabilityEvent{}, ev...), false}
		change(&in)
		want := 422
		if in.Events == nil {
			want = 400
		}
		status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, in), want)
	}
}
func TestReportNoEvidenceAndStale(t *testing.T) {
	now := time.Now()
	r := makeReport(uuid(), nil, now)
	if r.State != "no_snapshot" || r.RootCause != "unknown" {
		t.Fatal(r)
	}
	r = makeReport(uuid(), &StoredReliability{ReliabilitySnapshot{uuid(), sourceFixture, now.Add(-time.Hour), []ReliabilityEvent{}, true}, now}, now)
	if r.Freshness != "stale_snapshot" || r.State != "no_selected_markers_observed" || r.RootCause != "unknown" || !strings.Contains(r.Coverage, "incomplete") {
		t.Fatal(r)
	}
}
func TestReliabilityReportAdminAndHTML(t *testing.T) {
	dir, _, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	now := time.Now().UTC()
	ev, tr, _ := parseEvents(fixtureXML(now), now)
	status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, ReliabilitySnapshot{out.DeviceID, sourceFixture, now, ev, tr}), 200)
	path := s.URL + "/lab/reports/" + out.DeviceID
	res, e := c.Get(path)
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
	pw, _ := read(dir, "admin-password")
	req, _ := http.NewRequest("GET", path, nil)
	req.SetBasicAuth("lab-admin", string(pw))
	res, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(b), sourceFixture) || !strings.Contains(string(b), "Root cause:</b> unknown") || strings.Contains(string(b), "SECRET_FIXTURE_TEXT") {
		t.Fatalf("bad report %d", res.StatusCode)
	}
}
func TestReliabilityNestedFields(t *testing.T) {
	for _, raw := range []string{`{"provider":"x","provider":"y","event_id":41,"record_id":1,"at":"2026-12-04T00:00:00Z"}`, `{"provider":"x","event_id":41,"record_id":1,"at":"2026-12-04T00:00:00Z","bugcheck":null}`, `{"provider":"x","event_id":41,"record_id":1}`} {
		var e ReliabilityEvent
		if json.Unmarshal([]byte(raw), &e) == nil {
			t.Fatal("invalid nested event accepted")
		}
	}
}
