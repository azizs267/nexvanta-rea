package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func changeInputs(id string, n time.Time) (*StoredReliability, *StoredApplication) {
	u := func(r uint64, d time.Duration) ReliabilityEvent {
		return ce("Microsoft-Windows-WindowsUpdateClient", 19, r, n.Add(d))
	}
	sys := &StoredReliability{ReliabilitySnapshot{id, sourceFixture, n, []ReliabilityEvent{u(10, -6*time.Hour), u(11, -3*time.Hour), boot(12, n.Add(-2*time.Hour)), unclean(13, n.Add(-2*time.Hour)), u(14, -time.Minute)}, false}, n}
	crash := func(r uint64, d time.Duration) ReliabilityEvent {
		e := ce("Application Error", 1000, r, n.Add(d))
		e.App = "demo.exe"
		e.Module = "demo.dll"
		e.Exception = "c0000005"
		return e
	}
	app := &StoredApplication{ApplicationSnapshot{id, sourceFixture, n, []ReliabilityEvent{crash(10, -4*time.Hour), crash(11, -time.Hour), ce("Windows Error Reporting", 1001, 12, n.Add(-time.Hour)), ce("Application Hang", 1002, 13, n.Add(-30*time.Minute))}, false}, n}
	return sys, app
}
func TestChangeLinks(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	s, a := changeInputs(id, n)
	r := makeChangeReport(id, s, a, n)
	if len(r.Links) != 4 || len(r.UpdateMarkers) != 3 || r.RootCause != "unknown" {
		t.Fatal(r)
	}
	var got bool
	for _, l := range r.Links {
		if l.Channel == "System" {
			if len(l.Records) != 2 || l.PriorUpdateRecords[0] != 11 || l.CandidateUpdateCount != 2 || l.GapSeconds != 3600 {
				t.Fatal(l)
			}
		}
		if l.Channel == "Application" && l.Records[0] == 11 {
			got = true
			if len(l.EarlierMatchingAppRecords) != 1 || l.EarlierMatchingAppRecords[0] != 10 || l.PriorUpdateRecords[0] != 11 {
				t.Fatal(l)
			}
		}
	}
	if !got {
		t.Fatal("missing app link")
	}
}
func TestChangeStrictOrderingAndTies(t *testing.T) {
	n := time.Now()
	u := []ReliabilityEvent{ce("x", 19, 1, n.Add(-25*time.Hour)), ce("x", 19, 2, n), ce("x", 19, 3, n.Add(time.Second)), ce("x", 19, 4, n.Add(-time.Hour)), ce("x", 19, 5, n.Add(-time.Hour))}
	l, ok := findChangeLink(u, n, n.Add(-48*time.Hour), "System", "test", []uint64{1})
	if !ok || l.CandidateUpdateCount != 2 || len(l.PriorUpdateRecords) != 2 {
		t.Fatal(l)
	}
	if _, ok = findChangeLink(u[:3], n, n.Add(-48*time.Hour), "System", "test", []uint64{1}); ok {
		t.Fatal("invalid time association")
	}
}
func TestChangeQuality(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	for _, mut := range []func(*StoredReliability){func(s *StoredReliability) { s.Snapshot.Truncated = true }, func(s *StoredReliability) { s.Snapshot.CollectedAt = n.Add(-time.Hour) }, func(s *StoredReliability) { s.Snapshot.CollectedAt = n.Add(time.Second) }, func(s *StoredReliability) { s.Snapshot.DeviceID = uuid() }} {
		s, a := changeInputs(id, n)
		mut(s)
		r := makeChangeReport(id, s, a, n)
		if len(r.Links) != 0 || r.RootCause != "unknown" {
			t.Fatal(r)
		}
	}
}
func TestChangeCrossSourceAndSkew(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	for _, mut := range []func(*StoredApplication){func(a *StoredApplication) { a.Snapshot.Source = sourceApplication }, func(a *StoredApplication) { a.Snapshot.CollectedAt = n.Add(-6 * time.Minute) }, func(a *StoredApplication) { a.Snapshot.Truncated = true }, func(a *StoredApplication) { a.Snapshot.DeviceID = uuid() }} {
		s, a := changeInputs(id, n)
		mut(a)
		r := makeChangeReport(id, s, a, n)
		if len(r.Links) != 1 || r.Links[0].Channel != "System" || r.ApplicationStatus == "eligible_snapshot" {
			t.Fatal(r)
		}
	}
}
func TestChangeNoAnchorOrConflicting(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	s, a := changeInputs(id, n)
	s.Snapshot.Events = append(s.Snapshot.Events, intent(20, n.Add(-2*time.Hour-time.Minute)))
	r := makeChangeReport(id, s, a, n)
	for _, l := range r.Links {
		if l.Channel == "System" {
			t.Fatal(l)
		}
	}
	s.Snapshot.Events = []ReliabilityEvent{s.Snapshot.Events[0], s.Snapshot.Events[1], unclean(13, n.Add(-2*time.Hour))}
	r = makeChangeReport(id, s, a, n)
	for _, l := range r.Links {
		if l.Channel == "System" {
			t.Fatal(l)
		}
	}
	if r.SystemStatus != "boot_correlation_ineligible" {
		t.Fatal(r)
	}
}
func TestChangeMissingAndOverlap(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	s, a := changeInputs(id, n)
	r := makeChangeReport(id, nil, a, n)
	if len(r.Links) != 0 || r.ApplicationStatus != "system_snapshot_required" {
		t.Fatal(r)
	}
	a.Snapshot.CollectedAt = n.Add(-4 * time.Minute)
	a.Snapshot.Events = append(a.Snapshot.Events, ce("Application Hang", 1002, 98, n.Add(-2*time.Minute)))
	r = makeChangeReport(id, s, a, n)
	for _, l := range r.Links {
		if l.Channel == "Application" && l.Records[0] == 98 {
			t.Fatal("outside common observation window")
		}
	}
}
func TestChangeAuthorizedReportPersistence(t *testing.T) {
	dir, _, srv, c, tok := lab(t)
	out, dc, _ := device(t, dir, srv, c, tok)
	n := time.Now().UTC()
	s, a := changeInputs(out.DeviceID, n)
	status(t, dc, srv.URL+"/lab/agent/reliability", "", j(t, s.Snapshot), 200)
	status(t, dc, srv.URL+"/lab/agent/application", "", j(t, a.Snapshot), 200)
	pw, _ := read(dir, "admin-password")
	for _, path := range []string{"/lab/change/", "/lab/change-report/"} {
		req, _ := http.NewRequest("GET", srv.URL+path+out.DeviceID, nil)
		res, e := c.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatal(res.StatusCode)
		}
		req.SetBasicAuth("lab-admin", string(pw))
		res, e = c.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(b), "demo.exe") {
			t.Fatal(res.StatusCode, string(b))
		}
		if path == "/lab/change/" {
			var r ChangeReport
			if json.Unmarshal(b, &r) != nil || len(r.Links) != 4 {
				t.Fatal(string(b))
			}
		}
	}
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d := restored.s.Devices[out.DeviceID]
	r := makeChangeReport(out.DeviceID, d.Reliability, d.Application, n)
	if len(r.Links) != 4 {
		t.Fatal(r)
	}
}
