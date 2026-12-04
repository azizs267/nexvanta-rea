package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func incidentFixture(d Device, n time.Time, bp int, full bool) Device {
	p := PerformanceSample{n, 1000, 2000, bp}
	d.Performance = &StoredPerformance{PerformanceSnapshot{d.ID, sourceFixture, n, []PerformanceSample{p}}, n}
	d.CapacityHistory = nil
	if full {
		for i := 72; i >= 0; i-- {
			d.CapacityHistory = append(d.CapacityHistory, PerformanceSample{n.Add(-time.Duration(i) * time.Hour), 1000, 2000, bp})
		}
	}
	return evaluateCapacityIncident(d, n)
}
func TestIncidentForecastAndDedup(t *testing.T) {
	n := time.Now().UTC()
	id, p, h := capacityFixture(n, func(i int) int { return 7360 + 20*i })
	d := evaluateCapacityIncident(Device{ID: id, Performance: p, CapacityHistory: h}, n)
	if d.CapacityIncident == nil || d.CapacityIncident.Severity != "warning" || d.CapacityIncident.LastStatus != "projected_threshold" {
		t.Fatal(d.CapacityIncident)
	}
	first := *d.CapacityIncident
	d = incidentFixture(d, n.Add(time.Minute), 9700, false)
	if d.CapacityIncident.ID != first.ID || d.CapacityIncident.Severity != "high" || !d.CapacityIncident.OpenedAt.Equal(first.OpenedAt) {
		t.Fatal(d.CapacityIncident)
	}
	again := evaluateCapacityIncident(d, n.Add(time.Second+time.Minute))
	if *again.CapacityIncident != *d.CapacityIncident || len(again.CapacityIncidentHistory) != 0 {
		t.Fatal("duplicate changed incident")
	}
}
func TestIncidentRecoveryRequiresQuality(t *testing.T) {
	n := time.Now().UTC()
	d := incidentFixture(Device{ID: uuid()}, n, 9700, false)
	id := d.CapacityIncident.ID
	d = incidentFixture(d, n.Add(time.Minute), 8500, false)
	if d.CapacityIncident == nil || !d.CapacityIncident.RecoverySince.IsZero() {
		t.Fatal("sparse data cleared warning")
	}
	d = incidentFixture(d, n.Add(2*time.Minute), 8500, true)
	if d.CapacityIncident == nil || d.CapacityIncident.RecoverySince.IsZero() {
		t.Fatal("first low reading")
	}
	d = evaluateCapacityIncident(d, n.Add(3*time.Minute))
	if d.CapacityIncident == nil {
		t.Fatal("replayed reading cleared warning")
	}
	d = incidentFixture(d, n.Add(3*time.Minute), 8500, true)
	if d.CapacityIncident != nil || len(d.CapacityIncidentHistory) != 1 || d.CapacityIncidentHistory[0].ID != id || d.CapacityIncidentHistory[0].Status != "warning_cleared" {
		t.Fatal("recovery missing")
	}
	d = incidentFixture(d, n.Add(4*time.Minute), 9700, false)
	if d.CapacityIncident == nil || d.CapacityIncident.ID == id || len(d.CapacityIncidentHistory) != 1 {
		t.Fatal("new episode not distinct")
	}
}
func TestIncidentInterruptedRecovery(t *testing.T) {
	n := time.Now().UTC()
	d := incidentFixture(Device{ID: uuid()}, n, 9700, false)
	d = incidentFixture(d, n.Add(time.Minute), 8500, true)
	d = incidentFixture(d, n.Add(2*time.Minute), 9300, true)
	if d.CapacityIncident == nil || !d.CapacityIncident.RecoverySince.IsZero() {
		t.Fatal("hysteresis failed")
	}
	d = incidentFixture(d, n.Add(3*time.Minute), 8500, true)
	d = incidentFixture(d, n.Add(10*time.Minute), 8500, true)
	if d.CapacityIncident == nil || !d.CapacityIncident.RecoverySince.Equal(n.Add(10*time.Minute)) {
		t.Fatal("gap counted as recovery")
	}
}
func TestIncidentStaleAndDisabled(t *testing.T) {
	n := time.Now().UTC()
	d := incidentFixture(Device{ID: uuid()}, n, 9700, false)
	v := incidentViews(map[string]Device{d.ID: d}, n.Add(3*time.Minute))
	if len(v.Open) != 1 || v.Open[0].EvidenceState != "stale_or_future" {
		t.Fatal(v)
	}
	d.Disabled = true
	v = incidentViews(map[string]Device{d.ID: d}, n)
	if v.Open[0].EvidenceState != "device_disabled" {
		t.Fatal(v)
	}
}
func TestIncidentBoundedHistory(t *testing.T) {
	n := time.Now().UTC()
	d := Device{ID: uuid()}
	for i := 0; i < 35; i++ {
		at := n.Add(time.Duration(i*4) * time.Minute)
		d = incidentFixture(d, at, 9700, false)
		d = incidentFixture(d, at.Add(time.Minute), 8500, true)
		d = incidentFixture(d, at.Add(2*time.Minute), 8500, true)
	}
	if d.CapacityIncident != nil || len(d.CapacityIncidentHistory) != 32 {
		t.Fatal(len(d.CapacityIncidentHistory))
	}
}
func TestIncidentAPIAndPersistence(t *testing.T) {
	dir, _, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC()
	in := perfInput(out.DeviceID, n)
	in.Samples[len(in.Samples)-1].Disk = 9700
	status(t, dc, s.URL+"/lab/agent/performance", "", j(t, in), 200)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	d := restored.s.Devices[out.DeviceID]
	if d.CapacityIncident == nil {
		t.Fatal("incident not persisted on ingest")
	}
	id := d.CapacityIncident.ID
	in.CollectedAt = n.Add(time.Millisecond)
	status(t, dc, s.URL+"/lab/agent/performance", "", j(t, in), 200)
	restored, e = loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	if restored.s.Devices[out.DeviceID].CapacityIncident.ID != id {
		t.Fatal("duplicate episode")
	}
	url := s.URL + "/lab/incidents"
	resp, e := c.Get(url)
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
	req, _ := http.NewRequest("GET", url, nil)
	req.SetBasicAuth("lab-admin", string(pw))
	resp, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	var v IncidentList
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&v) != nil || len(v.Open) != 1 || v.Open[0].ID != id || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatal(resp.StatusCode, v)
	}
}
func TestIncidentSampleRegressionRejected(t *testing.T) {
	dir, _, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC()
	in := perfInput(out.DeviceID, n)
	status(t, dc, s.URL+"/lab/agent/performance", "", j(t, in), 200)
	in.CollectedAt = n.Add(time.Millisecond)
	in.Samples = in.Samples[:2]
	status(t, dc, s.URL+"/lab/agent/performance", "", j(t, in), 409)
}
