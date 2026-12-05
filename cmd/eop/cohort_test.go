package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

var cohortQ = CohortQuery{"Demo ERP", "Demo Systems", "demoerp.exe", "demo.dll", "c0000005"}

func cohortDevice(now time.Time, source, version string, affected bool) Device {
	id := uuid()
	is, ss, as := inventoryWindows, softwareWindows, sourceApplication
	if source == "synthetic" {
		is, ss, as = sourceFixture, sourceFixture, sourceFixture
	}
	old := now.Add(-2 * time.Hour)
	at := now.Add(-time.Minute)
	events := []ReliabilityEvent{}
	if affected {
		for j := 1; j <= 3; j++ {
			events = append(events, ReliabilityEvent{Provider: "Application Error", EventID: 1000, RecordID: uint64(j), At: at, App: cohortQ.App, Module: cohortQ.Module, Exception: cohortQ.Exception})
		}
	}
	return Device{ID: id, Inventory: &StoredInventory{InventorySnapshot{id, is, old, 8, 16 << 30, 512 << 30}, old}, Software: &StoredSoftware{SoftwareSnapshot{id, ss, old, true, []SoftwareTuple{{cohortQ.Name, cohortQ.Publisher, version}}}, old}, Application: &StoredApplication{ApplicationSnapshot{DeviceID: id, Source: as, CollectedAt: now, Events: events}, now}}
}
func cohortPut(m map[string]Device, d Device) { m[d.ID] = d }
func TestCohortComparisonAndDedup(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 4; i++ {
		cohortPut(m, cohortDevice(n, "synthetic", "2", i < 3))
		cohortPut(m, cohortDevice(n, "synthetic", "1", i == 0))
	}
	r := makeCohortReport(m, cohortQ, n)
	if r.Status != "comparison_available" || len(r.Groups) != 2 || !r.Groups[0].Concentration || r.Groups[0].Affected != 3 || r.Groups[0].Reporting != 4 || r.Groups[0].OtherAffected != 1 || r.Groups[0].OtherReporting != 4 || r.Groups[1].Concentration {
		t.Fatalf("%+v", r)
	}
}
func TestCohortSourceAndExactConfig(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 3; i++ {
		cohortPut(m, cohortDevice(n, "native", "2", true))
		cohortPut(m, cohortDevice(n, "synthetic", "2", false))
	}
	d := cohortDevice(n, "synthetic", "2", true)
	d.Inventory.Snapshot.VisibleLogicalCPUs = 4
	cohortPut(m, d)
	r := makeCohortReport(m, cohortQ, n)
	if len(r.Groups) != 3 || r.Coverage.Native != 3 || r.Coverage.Synthetic != 4 {
		t.Fatal(r)
	}
	for _, g := range r.Groups {
		if g.Concentration {
			t.Fatal(g)
		}
	}
}
func TestCohortExclusions(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for _, kind := range []string{"missing", "disabled", "stale", "truncated", "mixed", "incomplete", "late", "ambiguous", "wrong_product", "future", "wrong_identity", "late_receipt"} {
		d := cohortDevice(n, "synthetic", "2", true)
		switch kind {
		case "missing":
			d.Inventory = nil
		case "disabled":
			d.Disabled = true
		case "stale":
			d.Application.ReceivedAt = n.Add(-20 * time.Minute)
		case "truncated":
			d.Application.Snapshot.Truncated = true
		case "mixed":
			d.Inventory.Snapshot.Source = inventoryWindows
		case "incomplete":
			d.Software.Snapshot.Complete = false
		case "late":
			d.Inventory.Snapshot.CollectedAt = n.Add(-time.Minute)
			d.Inventory.ReceivedAt = n
		case "ambiguous":
			d.Software.Snapshot.Software = append(d.Software.Snapshot.Software, SoftwareTuple{cohortQ.Name, cohortQ.Publisher, "1"})
		case "wrong_product":
			d.Software.Snapshot.Software[0].Name = "Different"
		case "future":
			d.Application.ReceivedAt = n.Add(time.Second)
		case "wrong_identity":
			d.Inventory.Snapshot.DeviceID = uuid()
		case "late_receipt":
			d.Software.ReceivedAt = n.Add(-30 * time.Minute)
			d.Software.Snapshot.CollectedAt = n.Add(-35 * time.Minute)
		}
		cohortPut(m, d)
	}
	r := makeCohortReport(m, cohortQ, n)
	if len(r.Groups) != 0 || r.Coverage.Disabled != 1 || r.Coverage.Missing != 1 || r.Coverage.NoUniqueVersion != 2 || r.Coverage.Excluded != 8 {
		t.Fatal(r)
	}
}
func TestCohortBoundAndQuery(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < cohortMaxGroups+1; i++ {
		d := cohortDevice(n, "synthetic", "2", true)
		d.Inventory.Snapshot.VisibleLogicalCPUs = i + 1
		cohortPut(m, d)
	}
	r := makeCohortReport(m, cohortQ, n)
	if len(r.Groups) != cohortMaxGroups || r.TotalGroups != cohortMaxGroups+1 {
		t.Fatal(r)
	}
	for i := 0; i <= cohortMaxDevices; i++ {
		id := uuid()
		m[id] = Device{ID: id}
	}
	if makeCohortReport(m, cohortQ, n).Status != "scan_limit_exceeded" {
		t.Fatal("scan cap")
	}
	raw := cohortURL()
	if q, e := parseCohortQuery(raw); e != nil || q != cohortQ {
		t.Fatal(q, e)
	}
	for _, s := range []string{"", raw + "&name=Other", raw + "&extra=1", raw + "%zz"} {
		if _, e := parseCohortQuery(s); e == nil {
			t.Fatal("bad query accepted")
		}
	}
}
func cohortURL() string {
	return url.Values{"name": {cohortQ.Name}, "publisher": {cohortQ.Publisher}, "app": {cohortQ.App}, "module": {cohortQ.Module}, "exception": {cohortQ.Exception}}.Encode()
}
func TestCohortAdminRoute(t *testing.T) {
	dir, a, s, c, _ := lab(t)
	a.s.mu.Lock()
	cohortPut(a.s.s.Devices, cohortDevice(time.Now().UTC(), "synthetic", "2", true))
	a.s.mu.Unlock()
	u := s.URL + "/lab/cohorts?" + cohortURL()
	resp, e := c.Get(u)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal(resp.StatusCode)
	}
	pw, e := read(dir, "admin-password")
	if e != nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", u, nil)
	req.SetBasicAuth("lab-admin", string(pw))
	resp, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	var r CohortReport
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&r) != nil || len(r.Groups) != 1 || r.Groups[0].Affected != 1 || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal(resp.StatusCode, r)
	}
	req, _ = http.NewRequest("GET", s.URL+"/lab/cohorts", nil)
	req.SetBasicAuth("lab-admin", string(pw))
	resp2, e := c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 400 {
		t.Fatal(resp2.StatusCode)
	}
}
