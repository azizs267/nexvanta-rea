package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func fleetDevice(n time.Time, src string, records int) Device {
	id := uuid()
	ev := []ReliabilityEvent{}
	for i := 0; i < records; i++ {
		ev = append(ev, ReliabilityEvent{Provider: "Application Error", EventID: 1000, RecordID: uint64(i + 1), At: n.Add(-time.Minute), App: "demoerp.exe", Module: "demo.dll", Exception: "c0000005"})
	}
	return Device{ID: id, Application: &StoredApplication{Snapshot: ApplicationSnapshot{DeviceID: id, Source: src, CollectedAt: n, Events: ev}, ReceivedAt: n}}
}
func addFleet(m map[string]Device, d Device) { m[d.ID] = d }
func TestFleetDistinctDevicesAndCoverage(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for _, records := range []int{1, 2, 15, 0} {
		addFleet(m, fleetDevice(n, sourceFixture, records))
	}
	r := makeFleetReport(m, n)
	if r.Status != "common_signature_observed" || len(r.Groups) != 1 || r.Groups[0].Affected != 3 || r.Groups[0].Reporting != 4 || r.Groups[0].RootCause != "unknown" || len(r.Groups[0].Devices) != 3 {
		t.Fatalf("%+v", r)
	}
	if !r.Groups[0].FirstAt.Equal(n.Add(-time.Minute)) {
		t.Fatal(r)
	}
}
func TestFleetSeparatesSourcesAndSignatures(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for _, src := range []string{sourceFixture, sourceFixture, sourceApplication, sourceApplication} {
		addFleet(m, fleetDevice(n, src, 4))
	}
	d := fleetDevice(n, sourceFixture, 1)
	d.Application.Snapshot.Events[0].Exception = "80000003"
	addFleet(m, d)
	r := makeFleetReport(m, n)
	if len(r.Groups) != 0 || r.Coverage.Native != 2 || r.Coverage.Synthetic != 3 {
		t.Fatal(r)
	}
}
func TestFleetRejectsBadCoverage(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	addFleet(m, fleetDevice(n, sourceFixture, 1))
	for _, kind := range []string{"stale", "truncated", "future", "disabled", "missing", "mismatch", "old_event", "bad_provider", "receive_future"} {
		d := fleetDevice(n, sourceFixture, 1)
		switch kind {
		case "stale":
			d.Application.Snapshot.CollectedAt = n.Add(-16 * time.Minute)
		case "truncated":
			d.Application.Snapshot.Truncated = true
		case "future":
			d.Application.Snapshot.CollectedAt = n.Add(time.Second)
		case "disabled":
			d.Disabled = true
		case "missing":
			d.Application = nil
		case "mismatch":
			d.Application.Snapshot.DeviceID = uuid()
		case "old_event":
			d.Application.Snapshot.Events[0].At = n.Add(-61 * time.Minute)
		case "bad_provider":
			d.Application.Snapshot.Events[0].Provider = "other"
		case "receive_future":
			d.Application.ReceivedAt = n.Add(time.Second)
		}
		addFleet(m, d)
	}
	r := makeFleetReport(m, n)
	if len(r.Groups) != 0 || r.Coverage.Excluded != 6 || r.Coverage.Disabled != 1 || r.Coverage.Missing != 1 || r.Coverage.Synthetic != 2 {
		t.Fatal(r)
	}
}
func TestFleetBoundedOutput(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 105; i++ {
		addFleet(m, fleetDevice(n, sourceFixture, 1))
	}
	r := makeFleetReport(m, n)
	if len(r.Groups) != 1 || r.Groups[0].Affected != 105 || len(r.Groups[0].Devices) != fleetMaxListed {
		t.Fatal(r)
	}
	for i := 0; i < fleetMaxDevices; i++ {
		id := uuid()
		m[id] = Device{ID: id}
	}
	if makeFleetReport(m, n).Status != "scan_limit_exceeded" {
		t.Fatal("scan guard")
	}
}
func TestFleetAuthenticatedRoute(t *testing.T) {
	dir, a, s, c, _ := lab(t)
	n := time.Now().UTC()
	a.s.mu.Lock()
	for i := 0; i < 3; i++ {
		d := fleetDevice(n, sourceFixture, 1)
		a.s.s.Devices[d.ID] = d
	}
	a.s.mu.Unlock()
	res, e := c.Get(s.URL + "/lab/fleet")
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
	req, _ := http.NewRequest("GET", s.URL+"/lab/fleet", nil)
	req.SetBasicAuth("lab-admin", string(pw))
	res, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var r FleetReport
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&r) != nil || len(r.Groups) != 1 || r.Groups[0].Affected != 3 || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal(res.StatusCode, r)
	}
}

func TestFleetSplitCoverageInsufficient(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for _, src := range []string{sourceFixture, sourceFixture, sourceApplication, sourceApplication} {
		addFleet(m, fleetDevice(n, src, 1))
	}
	r := makeFleetReport(m, n)
	if r.Status != "insufficient_coverage" || len(r.Groups) != 0 {
		t.Fatal(r)
	}
}
