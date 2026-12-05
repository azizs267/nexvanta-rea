package main

import (
	"crypto/tls"
	"errors"
	"net/http"
	"path/filepath"
	"time"
)

const inventoryWindows = "windows_inventory_snapshot"
const inventoryFresh = 24 * time.Hour

type InventorySnapshot struct {
	DeviceID                 string    `json:"device_id"`
	Source                   string    `json:"source"`
	CollectedAt              time.Time `json:"collected_at"`
	VisibleLogicalCPUs       int       `json:"process_visible_logical_cpus"`
	OSVisibleRAMBytes        uint64    `json:"os_visible_ram_bytes"`
	OSVolumeCallerTotalBytes uint64    `json:"os_volume_caller_total_bytes"`
}
type StoredInventory struct {
	Snapshot   InventorySnapshot `json:"snapshot"`
	ReceivedAt time.Time         `json:"received_at"`
}
type InventoryReport struct {
	DeviceID   string           `json:"device_id"`
	Status     string           `json:"status"`
	Inventory  *StoredInventory `json:"inventory,omitempty"`
	Limitation string           `json:"limitation"`
}

func validateInventory(s InventorySnapshot, now time.Time) error {
	if !uuidRE.MatchString(s.DeviceID) || (s.Source != inventoryWindows && s.Source != sourceFixture) || s.CollectedAt.IsZero() || s.CollectedAt.Before(now.Add(-10*time.Minute)) || s.CollectedAt.After(now.Add(2*time.Minute)) || s.VisibleLogicalCPUs < 1 || s.VisibleLogicalCPUs > 65536 || s.OSVisibleRAMBytes == 0 || s.OSVolumeCallerTotalBytes == 0 {
		return errors.New("invalid inventory snapshot")
	}
	return nil
}

func (a *app) ingestInventory(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
		fail(w, 401, "device certificate required")
		return
	}
	c := r.TLS.PeerCertificates[0]
	id := c.Subject.CommonName
	var in InventorySnapshot
	if !decode(w, r, &in) {
		return
	}
	if id != in.DeviceID {
		fail(w, 403, "device identity mismatch")
		return
	}
	now := time.Now().UTC()
	if validateInventory(in, now) != nil {
		fail(w, 422, "invalid inventory snapshot")
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	d, ok := a.s.s.Devices[id]
	if !ok || d.Disabled || !equal(d.Fingerprint, digest(c.Raw)) || now.Before(c.NotBefore) || now.After(c.NotAfter) {
		fail(w, 403, "device not authorized")
		return
	}
	if d.Inventory != nil && (!in.CollectedAt.After(d.Inventory.Snapshot.CollectedAt) || in.Source != d.Inventory.Snapshot.Source) {
		fail(w, 409, "newer snapshot of same source required")
		return
	}
	d.Inventory = &StoredInventory{Snapshot: in, ReceivedAt: now}
	next := clone(a.s.s)
	next.Devices[id] = d
	if a.s.save(next) != nil {
		fail(w, 503, "persistence unavailable")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "accepted"})
}
func makeInventoryReport(d Device, now time.Time) InventoryReport {
	out := InventoryReport{DeviceID: d.ID, Status: "no_snapshot", Limitation: "Client-reported, not attested. CPU count is process-visible logical CPUs; RAM is OS-visible physical memory; OS volume total is caller-visible and may reflect quota, not physical drive size. No GPU, hardware model, serial, physical disk health, installed RAM, configuration-change attribution or verified hardware identity."}
	if d.Disabled {
		out.Status = "device_disabled"
		return out
	}
	if d.Inventory == nil {
		return out
	}
	s := d.Inventory
	if s.Snapshot.DeviceID != d.ID || s.ReceivedAt.IsZero() || validateInventory(s.Snapshot, s.ReceivedAt) != nil {
		out.Status = "invalid_snapshot"
		return out
	}
	out.Inventory = s
	if s.Snapshot.CollectedAt.After(now) || s.ReceivedAt.After(now) || now.Sub(s.Snapshot.CollectedAt) > inventoryFresh || now.Sub(s.ReceivedAt) > inventoryFresh {
		out.Status = "stale_or_future_snapshot"
		return out
	}
	out.Status = "available"
	return out
}
func (a *app) getInventory(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	a.s.mu.Lock()
	d, ok := a.s.s.Devices[r.PathValue("id")]
	a.s.mu.Unlock()
	if !ok {
		fail(w, 404, "device not found")
		return
	}
	jsonOut(w, 200, makeInventoryReport(d, time.Now().UTC()))
}
func submitInventory(dir string) error {
	id, e := read(dir, "device-id")
	if e != nil {
		return e
	}
	in, e := collectInventory()
	if e != nil {
		return e
	}
	in.DeviceID = string(id)
	in.Source = inventoryWindows
	if e = validateInventory(in, time.Now().UTC()); e != nil {
		return e
	}
	cert, e := tls.LoadX509KeyPair(filepath.Join(dir, "agent.pem"), filepath.Join(dir, "agent.key"))
	if e != nil {
		return e
	}
	c, e := client(dir, &cert)
	if e != nil {
		return e
	}
	defer c.CloseIdleConnections()
	var ack map[string]string
	return post(c, origin+"/lab/agent/inventory", "", in, &ack, 200)
}
