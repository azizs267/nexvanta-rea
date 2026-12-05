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

const softwareWindows = "windows_machine_software_snapshot"
const softwareLimit = 100
const softwareRowLimit = 1000
const softwareFresh = 24 * time.Hour

var softwareLabel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()+,&-]{0,79}$`)
var softwareVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._()+-]{0,39}$`)

type SoftwareTuple struct {
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
}

func (v *SoftwareTuple) UnmarshalJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	x, e := d.Token()
	if e != nil || x != json.Delim('{') {
		return errors.New("software object required")
	}
	seen := map[string]bool{}
	var out SoftwareTuple
	for d.More() {
		k, e := d.Token()
		s, ok := k.(string)
		if e != nil || !ok || seen[s] {
			return errors.New("invalid software field")
		}
		seen[s] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return errors.New("invalid software value")
		}
		switch s {
		case "name":
			e = json.Unmarshal(raw, &out.Name)
		case "publisher":
			e = json.Unmarshal(raw, &out.Publisher)
		case "version":
			e = json.Unmarshal(raw, &out.Version)
		default:
			return errors.New("unknown software field")
		}
		if e != nil {
			return e
		}
	}
	if _, e = d.Token(); e != nil || len(seen) != 3 || d.Decode(new(any)) != io.EOF {
		return errors.New("incomplete software object")
	}
	*v = out
	return nil
}

type SoftwareSnapshot struct {
	DeviceID    string          `json:"device_id"`
	Source      string          `json:"source"`
	CollectedAt time.Time       `json:"collected_at"`
	Complete    bool            `json:"complete"`
	Software    []SoftwareTuple `json:"software"`
}
type StoredSoftware struct {
	Snapshot   SoftwareSnapshot `json:"snapshot"`
	ReceivedAt time.Time        `json:"received_at"`
}
type SoftwareReport struct {
	DeviceID     string          `json:"device_id"`
	Status       string          `json:"status"`
	ChangeStatus string          `json:"change_status"`
	Latest       *StoredSoftware `json:"latest,omitempty"`
	PreviousAt   *time.Time      `json:"previous_at,omitempty"`
	Added        []SoftwareTuple `json:"newly_observed"`
	Removed      []SoftwareTuple `json:"no_longer_observed"`
	Limitation   string          `json:"limitation"`
}

func validSoftware(d SoftwareTuple) bool {
	return softwareLabel.MatchString(d.Name) && softwareLabel.MatchString(d.Publisher) && softwareVersion.MatchString(d.Version) && strings.TrimSpace(d.Name) == d.Name && strings.TrimSpace(d.Publisher) == d.Publisher && strings.TrimSpace(d.Version) == d.Version
}
func validateSoftware(s SoftwareSnapshot, now time.Time) error {
	if !uuidRE.MatchString(s.DeviceID) || (s.Source != sourceFixture && s.Source != softwareWindows) || s.CollectedAt.IsZero() || s.CollectedAt.Before(now.Add(-10*time.Minute)) || s.CollectedAt.After(now.Add(2*time.Minute)) || s.Software == nil || len(s.Software) > softwareLimit || (s.Complete && len(s.Software) == 0) {
		return errors.New("invalid software snapshot")
	}
	seen := map[SoftwareTuple]bool{}
	for _, d := range s.Software {
		if !validSoftware(d) || seen[d] {
			return errors.New("invalid software tuple")
		}
		seen[d] = true
	}
	return nil
}
func sortSoftware(v []SoftwareTuple) {
	sort.Slice(v, func(i, j int) bool {
		if v[i].Name != v[j].Name {
			return v[i].Name < v[j].Name
		}
		if v[i].Publisher != v[j].Publisher {
			return v[i].Publisher < v[j].Publisher
		}
		return v[i].Version < v[j].Version
	})
}

// Parse only selected machine uninstall registration fields. Invalid rows or row/tuple caps make coverage incomplete.
func parseSoftwareRows(raw []byte) ([]SoftwareTuple, bool, error) {
	var rows []struct {
		Name      string `json:"DisplayName"`
		Publisher string `json:"Publisher"`
		Version   string `json:"DisplayVersion"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&rows) != nil || rows == nil || d.Decode(new(any)) != io.EOF {
		return nil, false, errors.New("invalid software collector output")
	}
	complete := len(rows) > 0 && len(rows) <= softwareRowLimit
	seen := map[SoftwareTuple]bool{}
	if len(rows) > softwareRowLimit {
		rows = rows[:softwareRowLimit]
	}
	for _, v := range rows {
		p := SoftwareTuple{strings.TrimSpace(v.Name), strings.TrimSpace(v.Publisher), strings.TrimSpace(v.Version)}
		if !validSoftware(p) {
			complete = false
			continue
		}
		seen[p] = true
	}
	out := make([]SoftwareTuple, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sortSoftware(out)
	if len(out) > softwareLimit {
		out = out[:softwareLimit]
		complete = false
	}
	return out, complete, nil
}
func (a *app) ingestSoftware(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.PeerCertificates) == 0 {
		fail(w, 401, "device certificate required")
		return
	}
	c := r.TLS.PeerCertificates[0]
	id := c.Subject.CommonName
	var in SoftwareSnapshot
	if !decode(w, r, &in) {
		return
	}
	if id != in.DeviceID {
		fail(w, 403, "device identity mismatch")
		return
	}
	now := time.Now().UTC()
	if validateSoftware(in, now) != nil {
		fail(w, 422, "invalid software snapshot")
		return
	}
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	d, ok := a.s.s.Devices[id]
	if !ok || d.Disabled || !equal(d.Fingerprint, digest(c.Raw)) || now.Before(c.NotBefore) || now.After(c.NotAfter) {
		fail(w, 403, "device not authorized")
		return
	}
	if d.Software != nil && (!in.CollectedAt.After(d.Software.Snapshot.CollectedAt) || in.Source != d.Software.Snapshot.Source) {
		fail(w, 409, "newer snapshot of same source required")
		return
	}
	sortSoftware(in.Software)
	d.PreviousSoftware = d.Software
	d.Software = &StoredSoftware{in, now}
	next := clone(a.s.s)
	next.Devices[id] = d
	if err := evaluateSecurityIncidents(&next, now); err != nil {
		fail(w, 503, "security notification outbox unavailable")
		return
	}
	if a.s.save(next) != nil {
		fail(w, 503, "persistence unavailable")
		return
	}
	jsonOut(w, 200, map[string]string{"status": "accepted"})
}
func validStoredSoftware(s *StoredSoftware, id string) bool {
	return s != nil && s.Snapshot.DeviceID == id && !s.ReceivedAt.IsZero() && validateSoftware(s.Snapshot, s.ReceivedAt) == nil
}
func makeSoftwareReport(d Device, now time.Time) SoftwareReport {
	out := SoftwareReport{DeviceID: d.ID, Status: "no_snapshot", ChangeStatus: "not_comparable", Added: []SoftwareTuple{}, Removed: []SoftwareTuple{}, Limitation: "Client-reported machine-wide uninstall registration name/publisher/version tuples, not a complete installed software inventory. Complete means no known collection omissions in this restricted scope, not independently verified coverage. Differences are not proof of installs, removals, upgrades, vulnerabilities or root cause. Registry metadata is untrusted and may contain personal text; no per-user collection, paths or uninstall commands. No CVE matching."}
	if d.Disabled {
		out.Status = "device_disabled"
		return out
	}
	s := d.Software
	if s == nil {
		return out
	}
	if !validStoredSoftware(s, d.ID) {
		out.Status = "invalid_snapshot"
		return out
	}
	out.Latest = s
	if s.Snapshot.CollectedAt.After(now) || s.ReceivedAt.After(now) || now.Sub(s.Snapshot.CollectedAt) > softwareFresh || now.Sub(s.ReceivedAt) > softwareFresh {
		out.Status = "stale_or_future_snapshot"
		return out
	}
	if !s.Snapshot.Complete {
		out.Status = "incomplete_snapshot"
		return out
	}
	out.Status = "available"
	p := d.PreviousSoftware
	if !validStoredSoftware(p, d.ID) || !p.Snapshot.Complete || p.Snapshot.Source != s.Snapshot.Source || !s.Snapshot.CollectedAt.After(p.Snapshot.CollectedAt) || s.ReceivedAt.Before(p.ReceivedAt) || s.Snapshot.CollectedAt.Sub(p.Snapshot.CollectedAt) > softwareFresh || s.ReceivedAt.Sub(p.ReceivedAt) > softwareFresh {
		return out
	}
	if p.Snapshot.CollectedAt.After(p.ReceivedAt) || s.Snapshot.CollectedAt.After(s.ReceivedAt) {
		return out
	}
	at := p.Snapshot.CollectedAt
	out.PreviousAt = &at
	a, b := map[SoftwareTuple]bool{}, map[SoftwareTuple]bool{}
	for _, v := range p.Snapshot.Software {
		a[v] = true
	}
	for _, v := range s.Snapshot.Software {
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
	sortSoftware(out.Added)
	sortSoftware(out.Removed)
	out.ChangeStatus = "no_tuple_difference"
	if len(out.Added)+len(out.Removed) > 0 {
		out.ChangeStatus = "tuple_difference_observed"
	}
	return out
}
func (a *app) getSoftware(w http.ResponseWriter, r *http.Request) {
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
	jsonOut(w, 200, makeSoftwareReport(d, time.Now().UTC()))
}
func submitSoftware(dir string) error {
	id, e := read(dir, "device-id")
	if e != nil {
		return e
	}
	in, e := collectSoftware()
	if e != nil {
		return e
	}
	in.DeviceID = string(id)
	in.Source = softwareWindows
	if e = validateSoftware(in, time.Now().UTC()); e != nil {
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
	return post(c, origin+"/lab/agent/software", "", in, &ack, 200)
}
