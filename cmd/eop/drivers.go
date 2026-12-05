package main

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const driverWindows = "windows_pnp_driver_snapshot"
const driverLimit = 200
const driverRowLimit = 1000
const driverFresh = 24 * time.Hour

var driverINF = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,59}\.inf$`)
var driverVersion = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,10}){1,3}$`)

type DriverTuple struct {
	INF     string `json:"inf"`
	Version string `json:"version"`
}

func (v *DriverTuple) UnmarshalJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	x, e := d.Token()
	if e != nil || x != json.Delim('{') {
		return errors.New("driver object required")
	}
	seen := map[string]bool{}
	var out DriverTuple
	for d.More() {
		k, e := d.Token()
		s, ok := k.(string)
		if e != nil || !ok || seen[s] {
			return errors.New("invalid driver field")
		}
		seen[s] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return errors.New("invalid driver value")
		}
		switch s {
		case "inf":
			e = json.Unmarshal(raw, &out.INF)
		case "version":
			e = json.Unmarshal(raw, &out.Version)
		default:
			return errors.New("unknown driver field")
		}
		if e != nil {
			return e
		}
	}
	if _, e = d.Token(); e != nil || len(seen) != 2 || d.Decode(new(any)) != io.EOF {
		return errors.New("incomplete driver object")
	}
	*v = out
	return nil
}

type DriverSnapshot struct {
	DeviceID    string        `json:"device_id"`
	Source      string        `json:"source"`
	CollectedAt time.Time     `json:"collected_at"`
	Complete    bool          `json:"complete"`
	Drivers     []DriverTuple `json:"drivers"`
}
type StoredDrivers struct {
	Snapshot   DriverSnapshot `json:"snapshot"`
	ReceivedAt time.Time      `json:"received_at"`
}
type DriverReport struct {
	DeviceID     string         `json:"device_id"`
	Status       string         `json:"status"`
	ChangeStatus string         `json:"change_status"`
	Latest       *StoredDrivers `json:"latest,omitempty"`
	PreviousAt   *time.Time     `json:"previous_at,omitempty"`
	Added        []DriverTuple  `json:"newly_observed"`
	Removed      []DriverTuple  `json:"no_longer_observed"`
	Limitation   string         `json:"limitation"`
}

func validDriver(d DriverTuple) bool {
	return driverINF.MatchString(d.INF) && driverVersion.MatchString(d.Version)
}
func validateDrivers(s DriverSnapshot, now time.Time) error {
	if !uuidRE.MatchString(s.DeviceID) || (s.Source != sourceFixture && s.Source != driverWindows) || s.CollectedAt.IsZero() || s.CollectedAt.Before(now.Add(-10*time.Minute)) || s.CollectedAt.After(now.Add(2*time.Minute)) || s.Drivers == nil || len(s.Drivers) > driverLimit || (s.Complete && len(s.Drivers) == 0) {
		return errors.New("invalid driver snapshot")
	}
	seen := map[DriverTuple]bool{}
	for _, d := range s.Drivers {
		if !validDriver(d) || seen[d] {
			return errors.New("invalid driver tuple")
		}
		seen[d] = true
	}
	return nil
}
func sortDrivers(v []DriverTuple) {
	sort.Slice(v, func(i, j int) bool {
		if v[i].INF != v[j].INF {
			return v[i].INF < v[j].INF
		}
		return v[i].Version < v[j].Version
	})
}

// Parse only selected CIM fields. Invalid rows or row/tuple caps make coverage incomplete.
func parseDriverRows(raw []byte) ([]DriverTuple, bool, error) {
	var rows []struct {
		INF     string `json:"InfName"`
		Version string `json:"DriverVersion"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&rows) != nil || rows == nil || d.Decode(new(any)) != io.EOF {
		return nil, false, errors.New("invalid driver collector output")
	}
	complete := len(rows) > 0 && len(rows) <= driverRowLimit
	seen := map[DriverTuple]bool{}
	if len(rows) > driverRowLimit {
		rows = rows[:driverRowLimit]
	}
	for _, v := range rows {
		p := DriverTuple{strings.ToLower(strings.TrimSpace(v.INF)), strings.TrimSpace(v.Version)}
		if !validDriver(p) {
			complete = false
			continue
		}
		seen[p] = true
	}
	out := make([]DriverTuple, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sortDrivers(out)
	if len(out) > driverLimit {
		out = out[:driverLimit]
		complete = false
	}
	return out, complete, nil
}
func (a *app) ingestDrivers(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
		fail(w, 401, "device certificate required")
		return
	}
	c := r.TLS.PeerCertificates[0]
	id := c.Subject.CommonName
	var in DriverSnapshot
	if !decode(w, r, &in) {
		return
	}
	if id != in.DeviceID {
		fail(w, 403, "device identity mismatch")
		return
	}
	now := time.Now().UTC()
	if validateDrivers(in, now) != nil {
		fail(w, 422, "invalid driver snapshot")
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	d, ok := a.s.s.Devices[id]
	if !ok || d.Disabled || !equal(d.Fingerprint, digest(c.Raw)) || now.Before(c.NotBefore) || now.After(c.NotAfter) {
		fail(w, 403, "device not authorized")
		return
	}
	if d.Drivers != nil && (!in.CollectedAt.After(d.Drivers.Snapshot.CollectedAt) || in.Source != d.Drivers.Snapshot.Source) {
		fail(w, 409, "newer snapshot of same source required")
		return
	}
	sortDrivers(in.Drivers)
	d.PreviousDrivers = d.Drivers
	d.Drivers = &StoredDrivers{in, now}
	next := clone(a.s.s)
	next.Devices[id] = d
	if a.s.save(next) != nil {
		fail(w, 503, "persistence unavailable")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "accepted"})
}
func validStoredDrivers(s *StoredDrivers, id string) bool {
	return s != nil && s.Snapshot.DeviceID == id && !s.ReceivedAt.IsZero() && validateDrivers(s.Snapshot, s.ReceivedAt) == nil
}
func makeDriverReport(d Device, now time.Time) DriverReport {
	out := DriverReport{DeviceID: d.ID, Status: "no_snapshot", ChangeStatus: "not_comparable", Added: []DriverTuple{}, Removed: []DriverTuple{}, Limitation: "Client-reported PnP INF/version observations, not a complete driver store or stable device identity. Complete means collector did not encounter known omissions, not independently verified coverage. Changes are observed tuple differences, not proof of installation, removal, upgrade, regression or root cause. INF aliases are local; no cross-device matching."}
	if d.Disabled {
		out.Status = "device_disabled"
		return out
	}
	s := d.Drivers
	if s == nil {
		return out
	}
	if !validStoredDrivers(s, d.ID) {
		out.Status = "invalid_snapshot"
		return out
	}
	out.Latest = s
	if s.Snapshot.CollectedAt.After(now) || s.ReceivedAt.After(now) || now.Sub(s.Snapshot.CollectedAt) > driverFresh || now.Sub(s.ReceivedAt) > driverFresh {
		out.Status = "stale_or_future_snapshot"
		return out
	}
	if !s.Snapshot.Complete {
		out.Status = "incomplete_snapshot"
		return out
	}
	out.Status = "available"
	p := d.PreviousDrivers
	if !validStoredDrivers(p, d.ID) || !p.Snapshot.Complete || p.Snapshot.Source != s.Snapshot.Source || !s.Snapshot.CollectedAt.After(p.Snapshot.CollectedAt) || s.ReceivedAt.Before(p.ReceivedAt) || s.Snapshot.CollectedAt.Sub(p.Snapshot.CollectedAt) > driverFresh || s.ReceivedAt.Sub(p.ReceivedAt) > driverFresh {
		return out
	}
	if p.Snapshot.CollectedAt.After(p.ReceivedAt) || s.Snapshot.CollectedAt.After(s.ReceivedAt) {
		return out
	}
	at := p.Snapshot.CollectedAt
	out.PreviousAt = &at
	a, b := map[DriverTuple]bool{}, map[DriverTuple]bool{}
	for _, v := range p.Snapshot.Drivers {
		a[v] = true
	}
	for _, v := range s.Snapshot.Drivers {
		b[v] = true
		if !a[v] {
			out.Added = append(out.Added, v)
		}
	}
	for v := range a {
		if !b[v] {
			out.Removed = append(out.Removed, v)
		}
	}
	sortDrivers(out.Added)
	sortDrivers(out.Removed)
	out.ChangeStatus = "no_tuple_difference"
	if len(out.Added)+len(out.Removed) > 0 {
		out.ChangeStatus = "tuple_difference_observed"
	}
	return out
}
func (a *app) getDrivers(w http.ResponseWriter, r *http.Request) {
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
	jsonOut(w, 200, makeDriverReport(d, time.Now().UTC()))
}
func submitDrivers(dir string) error {
	id, e := read(dir, "device-id")
	if e != nil {
		return e
	}
	in, e := collectDrivers()
	if e != nil {
		return e
	}
	in.DeviceID = string(id)
	in.Source = driverWindows
	if e = validateDrivers(in, time.Now().UTC()); e != nil {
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
	return post(c, origin+"/lab/agent/drivers", "", in, &ack, 200)
}
