package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func inventoryInput(id string, n time.Time) InventorySnapshot {
	return InventorySnapshot{id, sourceFixture, n, 8, 16 << 30, 512 << 30}
}
func TestInventoryValidation(t *testing.T) {
	n := time.Now().UTC()
	s := inventoryInput(uuid(), n)
	if e := validateInventory(s, n); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*InventorySnapshot){func(s *InventorySnapshot) { s.DeviceID = "x" }, func(s *InventorySnapshot) { s.Source = "x" }, func(s *InventorySnapshot) { s.VisibleLogicalCPUs = 0 }, func(s *InventorySnapshot) { s.OSVisibleRAMBytes = 0 }, func(s *InventorySnapshot) { s.OSVolumeCallerTotalBytes = 0 }, func(s *InventorySnapshot) { s.CollectedAt = n.Add(-11 * time.Minute) }, func(s *InventorySnapshot) { s.CollectedAt = n.Add(3 * time.Minute) }} {
		bad := s
		change(&bad)
		if validateInventory(bad, n) == nil {
			t.Fatal(bad)
		}
	}
}
func TestInventoryReportQuality(t *testing.T) {
	n := time.Now().UTC()
	d := Device{ID: uuid()}
	if makeInventoryReport(d, n).Status != "no_snapshot" {
		t.Fatal("missing")
	}
	d.Inventory = &StoredInventory{inventoryInput(d.ID, n), n}
	if makeInventoryReport(d, n).Status != "available" {
		t.Fatal("fresh")
	}
	if makeInventoryReport(d, n.Add(25*time.Hour)).Status != "stale_or_future_snapshot" {
		t.Fatal("stale")
	}
	if makeInventoryReport(d, n.Add(-time.Second)).Status != "stale_or_future_snapshot" {
		t.Fatal("future")
	}
	d.Inventory.Snapshot.DeviceID = uuid()
	if makeInventoryReport(d, n).Status != "invalid_snapshot" {
		t.Fatal("wrong device")
	}
	d.Disabled = true
	if out := makeInventoryReport(d, n); out.Status != "device_disabled" || out.Inventory != nil {
		t.Fatal(out)
	}
}
func TestInventoryAuthenticationPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC()
	in := inventoryInput(out.DeviceID, n)
	u := s.URL + "/lab/agent/inventory"
	status(t, c, u, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, u, "", j(t, wrong), 403)
	status(t, dc, u, "", j(t, in), 200)
	status(t, dc, u, "", j(t, in), 409)
	wrong = in
	wrong.Source = inventoryWindows
	wrong.CollectedAt = n.Add(time.Second)
	status(t, dc, u, "", j(t, wrong), 409)
	status(t, dc, u, "", []byte(`{"device_id":"x"}`), 400)
	restored, e := loadStore(dir)
	if e != nil || restored.s.Devices[out.DeviceID].Inventory == nil {
		t.Fatal(e)
	}
	req, _ := http.NewRequest("GET", s.URL+"/lab/inventory/"+out.DeviceID, nil)
	res, e := c.Do(req)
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
	req.SetBasicAuth("lab-admin", string(pw))
	res, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var report InventoryReport
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&report) != nil || report.Status != "available" || report.Inventory.Snapshot.OSVisibleRAMBytes != in.OSVisibleRAMBytes {
		t.Fatal(res.StatusCode, report)
	}
	a.s.mu.Lock()
	next := clone(a.s.s)
	d := next.Devices[out.DeviceID]
	d.Disabled = true
	next.Devices[out.DeviceID] = d
	e = a.s.save(next)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	in.CollectedAt = n.Add(time.Second)
	status(t, dc, u, "", j(t, in), 403)
}
