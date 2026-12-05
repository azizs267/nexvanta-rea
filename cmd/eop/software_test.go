package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func softwareInput(id string, n time.Time) SoftwareSnapshot {
	return SoftwareSnapshot{id, sourceFixture, n, true, []SoftwareTuple{{"Demo ERP", "Demo Vendor", "1.2.0"}, {"Demo Editor", "Demo Vendor", "2.0"}}}
}
func TestSoftwareCollectorParsing(t *testing.T) {
	rows, ok, e := parseSoftwareRows([]byte(`[{"DisplayName":"Demo ERP","Publisher":"Demo Vendor","DisplayVersion":"1.2.0"},{"DisplayName":"Demo ERP","Publisher":"Demo Vendor","DisplayVersion":"1.2.0"}]`))
	if e != nil || !ok || len(rows) != 1 {
		t.Fatal(rows, ok, e)
	}
	rows, ok, e = parseSoftwareRows([]byte(`[{"DisplayName":"C:\\Users\\Alice","Publisher":"Demo Vendor","DisplayVersion":"1.0"},{"DisplayName":"Demo ERP","Publisher":null,"DisplayVersion":"1.0"}]`))
	if e != nil || ok || len(rows) != 0 {
		t.Fatal(rows, ok, e)
	}
	for _, v := range []string{`null`, `[] []`, `[{"DisplayName":"Demo","InstallLocation":"C:\\test"}]`} {
		if _, _, e := parseSoftwareRows([]byte(v)); e == nil {
			t.Fatal(v)
		}
	}
	var many []string
	for i := 0; i < softwareLimit+1; i++ {
		many = append(many, fmt.Sprintf(`{"DisplayName":"Demo %d","Publisher":"Vendor","DisplayVersion":"1.0"}`, i))
	}
	rows, ok, e = parseSoftwareRows([]byte("[" + strings.Join(many, ",") + "]"))
	if e != nil || ok || len(rows) != softwareLimit {
		t.Fatal(len(rows), ok, e)
	}
}
func TestSoftwareStrictValidation(t *testing.T) {
	n := time.Now().UTC()
	s := softwareInput(uuid(), n)
	if validateSoftware(s, n) != nil {
		t.Fatal(s)
	}
	for _, raw := range []string{`{"name":"a","publisher":"b","version":"1","version":"2"}`, `{"name":"a","publisher":null,"version":"1"}`, `{"name":"a","version":"1"}`, `{"name":"a","publisher":"b","version":"1","path":"x"}`} {
		var x SoftwareTuple
		if json.Unmarshal([]byte(raw), &x) == nil {
			t.Fatal(raw)
		}
	}
	for _, change := range []func(*SoftwareSnapshot){func(v *SoftwareSnapshot) { v.Software = nil }, func(v *SoftwareSnapshot) { v.Software = append(v.Software, v.Software[0]) }, func(v *SoftwareSnapshot) { v.Software[0].Publisher = "a@b.com" }, func(v *SoftwareSnapshot) { v.Software[0].Version = "../1" }, func(v *SoftwareSnapshot) { v.Source = "other" }, func(v *SoftwareSnapshot) { v.CollectedAt = n.Add(-11 * time.Minute) }} {
		v := softwareInput(s.DeviceID, n)
		change(&v)
		if validateSoftware(v, n) == nil {
			t.Fatal(v)
		}
	}
	s.Software = []SoftwareTuple{}
	for i := 0; i < softwareLimit; i++ {
		s.Software = append(s.Software, SoftwareTuple{fmt.Sprintf("%03d%s", i, strings.Repeat("a", 77)), strings.Repeat("b", 80), strings.Repeat("9", 40)})
	}
	b, e := json.Marshal(s)
	if e != nil || len(b) > maxBody || validateSoftware(s, n) != nil {
		t.Fatal(len(b), e)
	}
}
func TestSoftwareComparisonQuality(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	p := softwareInput(id, n.Add(-time.Hour))
	s := softwareInput(id, n)
	s.Software[0].Version = "2.0"
	d := Device{ID: id, Software: &StoredSoftware{s, n}, PreviousSoftware: &StoredSoftware{p, p.CollectedAt}}
	r := makeSoftwareReport(d, n)
	if r.Status != "available" || r.ChangeStatus != "tuple_difference_observed" || len(r.Added) != 1 || len(r.Removed) != 1 {
		t.Fatal(r)
	}
	for _, change := range []func(*Device){func(v *Device) { v.PreviousSoftware = nil }, func(v *Device) { v.PreviousSoftware.Snapshot.Complete = false }, func(v *Device) { v.Software.Snapshot.Complete = false }, func(v *Device) { v.PreviousSoftware.Snapshot.Source = softwareWindows }, func(v *Device) {
		v.PreviousSoftware.Snapshot.CollectedAt = n.Add(-25 * time.Hour)
		v.PreviousSoftware.ReceivedAt = v.PreviousSoftware.Snapshot.CollectedAt
	}, func(v *Device) { v.Disabled = true }} {
		p := softwareInput(id, n.Add(-time.Hour))
		s := softwareInput(id, n)
		v := Device{ID: id, Software: &StoredSoftware{s, n}, PreviousSoftware: &StoredSoftware{p, p.CollectedAt}}
		change(&v)
		r := makeSoftwareReport(v, n)
		if r.ChangeStatus != "not_comparable" || len(r.Added)+len(r.Removed) != 0 {
			t.Fatal(r)
		}
	}
	if makeSoftwareReport(d, n.Add(25*time.Hour)).Status != "stale_or_future_snapshot" {
		t.Fatal("stale")
	}
}
func TestSoftwareAuthenticatedPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC().Add(-time.Minute)
	in := softwareInput(out.DeviceID, n)
	u := s.URL + "/lab/agent/software"
	status(t, c, u, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, u, "", j(t, wrong), 403)
	status(t, dc, u, "", j(t, in), 200)
	status(t, dc, u, "", j(t, in), 409)
	in.CollectedAt = n.Add(time.Second)
	wrong = in
	wrong.Source = softwareWindows
	status(t, dc, u, "", j(t, wrong), 409)
	in.Software[0].Version = "3.0"
	status(t, dc, u, "", j(t, in), 200)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := makeSoftwareReport(restored.s.Devices[out.DeviceID], time.Now().UTC())
	if r.ChangeStatus != "tuple_difference_observed" || len(r.Added) != 1 || r.Added[0].Version != "3.0" {
		t.Fatal(r)
	}
	url := s.URL + "/lab/software/" + out.DeviceID
	res, e := c.Get(url)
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
	req, _ := http.NewRequest("GET", url, nil)
	req.SetBasicAuth("lab-admin", string(pw))
	res, e = c.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&r) != nil || r.ChangeStatus != "tuple_difference_observed" {
		t.Fatal(res.StatusCode, r)
	}
	a.s.mu.Lock()
	next := clone(a.s.s)
	d := next.Devices[out.DeviceID]
	d.Disabled = true
	next.Devices[d.ID] = d
	e = a.s.save(next)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	in.CollectedAt = n.Add(2 * time.Second)
	status(t, dc, u, "", j(t, in), 403)
}
