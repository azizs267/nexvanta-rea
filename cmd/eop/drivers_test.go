package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func driverInput(id string, n time.Time) DriverSnapshot {
	return DriverSnapshot{id, sourceFixture, n, true, []DriverTuple{{"oem1.inf", "1.2.3.4"}, {"oem2.inf", "2.0"}}}
}
func TestDriverCollectorParsing(t *testing.T) {
	rows, complete, e := parseDriverRows([]byte(`[{"InfName":"OEM1.INF","DriverVersion":"1.2.3.4"},{"InfName":"oem1.inf","DriverVersion":"1.2.3.4"},{"InfName":"oem2.inf","DriverVersion":"2.0"}]`))
	if e != nil || !complete || len(rows) != 2 || rows[0].INF != "oem1.inf" {
		t.Fatal(rows, complete, e)
	}
	rows, complete, e = parseDriverRows([]byte(`[{"InfName":"C:\\Users\\alice\\oem1.inf","DriverVersion":"1.0"},{"InfName":"oem2.inf","DriverVersion":null}]`))
	if e != nil || complete || len(rows) != 0 {
		t.Fatal(rows, complete, e)
	}
	for _, raw := range []string{`null`, `{"InfName":"oem1.inf"}`, `[] []`, `[{"InfName":"a.inf","DriverVersion":"1.0","DeviceID":"secret"}]`} {
		if _, _, e := parseDriverRows([]byte(raw)); e == nil {
			t.Fatal(raw)
		}
	}
	var many []string
	for i := 0; i < driverLimit+1; i++ {
		many = append(many, fmt.Sprintf(`{"InfName":"oem%d.inf","DriverVersion":"1.0"}`, i))
	}
	rows, complete, e = parseDriverRows([]byte("[" + strings.Join(many, ",") + "]"))
	if e != nil || complete || len(rows) != driverLimit {
		t.Fatal(len(rows), complete, e)
	}
	many = make([]string, driverRowLimit+1)
	for i := range many {
		many[i] = `{"InfName":"a.inf","DriverVersion":"1.0"}`
	}
	rows, complete, e = parseDriverRows([]byte("[" + strings.Join(many, ",") + "]"))
	if e != nil || complete || len(rows) != 1 {
		t.Fatal(rows, complete, e)
	}
}
func TestDriverStrictValidation(t *testing.T) {
	n := time.Now().UTC()
	s := driverInput(uuid(), n)
	if validateDrivers(s, n) != nil {
		t.Fatal(s)
	}
	for _, raw := range []string{`{"inf":"a.inf","version":"1.0","version":"2.0"}`, `{"inf":"a.inf","version":null}`, `{"inf":"a.inf"}`, `{"inf":"a.inf","version":"1.0","extra":1}`, `{"INF":"a.inf","version":"1.0"}`} {
		var p DriverTuple
		if json.Unmarshal([]byte(raw), &p) == nil {
			t.Fatal(raw)
		}
	}
	for _, change := range []func(*DriverSnapshot){func(v *DriverSnapshot) { v.Drivers = nil }, func(v *DriverSnapshot) { v.Drivers = []DriverTuple{} }, func(v *DriverSnapshot) { v.Drivers = append(v.Drivers, v.Drivers[0]) }, func(v *DriverSnapshot) { v.Drivers[0].INF = "../a.inf" }, func(v *DriverSnapshot) { v.Drivers[0].Version = "unknown" }, func(v *DriverSnapshot) { v.Source = "x" }, func(v *DriverSnapshot) { v.CollectedAt = n.Add(-11 * time.Minute) }} {
		v := driverInput(s.DeviceID, n)
		change(&v)
		if validateDrivers(v, n) == nil {
			t.Fatal(v)
		}
	}
	s.Drivers = []DriverTuple{}
	for i := 0; i < driverLimit; i++ {
		s.Drivers = append(s.Drivers, DriverTuple{fmt.Sprintf("%03d%s.inf", i, strings.Repeat("a", 57)), strings.Repeat("9", 10) + ".9999999999.9999999999.9999999999"})
	}
	b, e := json.Marshal(s)
	if e != nil || len(b) > maxBody || validateDrivers(s, n) != nil {
		t.Fatal(len(b), e)
	}
}
func TestDriverComparisonQuality(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	p := driverInput(id, n.Add(-time.Hour))
	s := driverInput(id, n)
	s.Drivers[0].Version = "2.0"
	d := Device{ID: id, Drivers: &StoredDrivers{s, n}, PreviousDrivers: &StoredDrivers{p, p.CollectedAt}}
	r := makeDriverReport(d, n)
	if r.Status != "available" || r.ChangeStatus != "tuple_difference_observed" || len(r.Added) != 1 || len(r.Removed) != 1 || r.Added[0].Version != "2.0" {
		t.Fatal(r)
	}
	for _, change := range []func(*Device){func(v *Device) { v.PreviousDrivers = nil }, func(v *Device) { v.PreviousDrivers.Snapshot.Complete = false }, func(v *Device) { v.Drivers.Snapshot.Complete = false }, func(v *Device) { v.PreviousDrivers.Snapshot.Source = driverWindows }, func(v *Device) {
		v.PreviousDrivers.Snapshot.CollectedAt = n.Add(-25 * time.Hour)
		v.PreviousDrivers.ReceivedAt = v.PreviousDrivers.Snapshot.CollectedAt
	}, func(v *Device) { v.PreviousDrivers.ReceivedAt = n.Add(time.Second) }, func(v *Device) { v.Disabled = true }} {
		p := driverInput(id, n.Add(-time.Hour))
		s := driverInput(id, n)
		v := Device{ID: id, Drivers: &StoredDrivers{s, n}, PreviousDrivers: &StoredDrivers{p, p.CollectedAt}}
		change(&v)
		r := makeDriverReport(v, n)
		if r.ChangeStatus != "not_comparable" || len(r.Added)+len(r.Removed) != 0 {
			t.Fatal(r)
		}
	}
	if r = makeDriverReport(d, n.Add(25*time.Hour)); r.Status != "stale_or_future_snapshot" || r.ChangeStatus != "not_comparable" {
		t.Fatal(r)
	}
}
func TestDriversAuthenticatedPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC().Add(-time.Minute)
	in := driverInput(out.DeviceID, n)
	u := s.URL + "/lab/agent/drivers"
	status(t, c, u, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, u, "", j(t, wrong), 403)
	status(t, dc, u, "", j(t, in), 200)
	status(t, dc, u, "", j(t, in), 409)
	in.CollectedAt = n.Add(time.Second)
	wrong = in
	wrong.Source = driverWindows
	status(t, dc, u, "", j(t, wrong), 409)
	in.Drivers[0].Version = "3.0"
	status(t, dc, u, "", j(t, in), 200)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := makeDriverReport(restored.s.Devices[out.DeviceID], time.Now().UTC())
	if r.ChangeStatus != "tuple_difference_observed" || len(r.Added) != 1 || r.Added[0].Version != "3.0" {
		t.Fatal(r)
	}
	url := s.URL + "/lab/drivers/" + out.DeviceID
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
