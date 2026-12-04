package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPerformanceCounters(t *testing.T) {
	if v, e := cpuBasisPoints(10, 20, 30, 50, 80, 70); e != nil || v != 6000 {
		t.Fatal(v, e)
	}
	if v, e := usedBasisPoints(100, 25); e != nil || v != 7500 {
		t.Fatal(v, e)
	}
	for _, a := range [][6]uint64{{10, 20, 30, 9, 80, 70}, {10, 20, 30, 50, 30, 70}, {10, 20, 30, 10, 20, 30}} {
		if _, e := cpuBasisPoints(a[0], a[1], a[2], a[3], a[4], a[5]); e == nil {
			t.Fatal(a)
		}
	}
	if _, e := usedBasisPoints(100, 101); e == nil {
		t.Fatal("invalid capacity")
	}
}
func TestPerformanceStrictSample(t *testing.T) {
	for _, raw := range []string{`{"at":"2026-01-01T00:00:00Z","cpu_bp":0,"ram_bp":1}`, `{"at":"2026-01-01T00:00:00Z","cpu_bp":0,"cpu_bp":1,"ram_bp":1,"os_volume_used_bp":2}`, `{"at":"2026-01-01T00:00:00Z","cpu_bp":null,"ram_bp":1,"os_volume_used_bp":2}`, `{"at":"2026-01-01T00:00:00Z","cpu_bp":0,"ram_bp":1,"os_volume_used_bp":2,"secret":"x"}`} {
		var s PerformanceSample
		if json.Unmarshal([]byte(raw), &s) == nil {
			t.Fatal(raw)
		}
	}
}
func perfInput(id string, n time.Time) PerformanceSnapshot {
	return PerformanceSnapshot{id, sourceFixture, n, []PerformanceSample{{n.Add(-20 * time.Minute), 9000, 9200, 8000}, {n.Add(-11 * time.Minute), 9500, 9400, 8100}, {n.Add(-time.Minute), 4000, 6000, 8200}}}
}
func TestPerformanceValidation(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	if e := validatePerformance(perfInput(id, n), n); e != nil {
		t.Fatal(e)
	}
	for _, f := range []func(*PerformanceSnapshot){func(s *PerformanceSnapshot) { s.Samples[0].CPU = 10001 }, func(s *PerformanceSnapshot) { s.Samples[0].At = n.Add(-31 * time.Minute) }, func(s *PerformanceSnapshot) { s.Samples[1].At = s.Samples[0].At }, func(s *PerformanceSnapshot) { s.Samples[2].At = n.Add(time.Second) }, func(s *PerformanceSnapshot) { s.Source = "invalid" }, func(s *PerformanceSnapshot) { s.Samples = nil }} {
		s := perfInput(id, n)
		f(&s)
		if validatePerformance(s, n) == nil {
			t.Fatal(s)
		}
	}
}
func TestPerformanceLocalHistory(t *testing.T) {
	n := time.Now().UTC()
	old := []PerformanceSample{}
	for i := 0; i < 100; i++ {
		var e error
		old, e = appendPerformance(old, PerformanceSample{n.Add(time.Duration(i) * 30 * time.Second), 1, 2, 3})
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(old) != 60 || old[0].At.Before(old[len(old)-1].At.Add(-performanceWindow)) {
		t.Fatal(old)
	}
	dir := t.TempDir()
	if e := savePerformanceFile(dir, old); e != nil {
		t.Fatal(e)
	}
	s, e := readPerformanceFile(filepath.Join(dir, "performance-history.json"))
	if e != nil || len(s) != 60 || !s[0].At.Equal(old[0].At) {
		t.Fatal(e)
	}
	if _, e = appendPerformance(s, s[0]); e == nil {
		t.Fatal("clock rewind accepted")
	}
	s, e = appendPerformance(s, PerformanceSample{n.Add(2 * time.Hour), 1, 2, 3})
	if e != nil || len(s) != 1 {
		t.Fatal(s, e)
	}
	p := filepath.Join(dir, "too-big")
	if e = os.WriteFile(p, []byte(strings.Repeat("x", maxBody+1)), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = readPerformanceFile(p); e == nil {
		t.Fatal("oversize accepted")
	}
}
func TestPerformancePreBootEvidence(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	p := &StoredPerformance{perfInput(id, n), n}
	b := n.Add(-10 * time.Minute)
	r := &StoredReliability{ReliabilitySnapshot{id, sourceFixture, n, []ReliabilityEvent{boot(1, b), unclean(2, b)}, false}, n}
	out := makePerformanceReport(id, p, r, n)
	if out.Status != "available" || out.RootCause != "unknown" || len(out.PreBoot) != 1 || len(out.PreBoot[0].Samples) != 2 {
		t.Fatal(out)
	}
	r.Snapshot.Source = sourceWindows
	if len(makePerformanceReport(id, p, r, n).PreBoot) != 0 {
		t.Fatal("mixed sources")
	}
	r.Snapshot.Source = sourceFixture
	r.Snapshot.Truncated = true
	if len(makePerformanceReport(id, p, r, n).PreBoot) != 0 {
		t.Fatal("truncated")
	}
	if out := makePerformanceReport(id, p, r, n.Add(20*time.Minute)); out.Status != "stale_or_future_snapshot" || len(out.PreBoot) != 0 {
		t.Fatal(out)
	}
}
func TestPerformanceAuthenticationPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC()
	in := perfInput(out.DeviceID, n)
	u := s.URL + "/lab/agent/performance"
	status(t, c, u, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, u, "", j(t, wrong), 403)
	status(t, dc, u, "", j(t, in), 200)
	status(t, dc, u, "", j(t, in), 409)
	wrong = in
	wrong.Source = performanceWindows
	wrong.CollectedAt = n.Add(time.Second)
	status(t, dc, u, "", j(t, wrong), 409)
	restored, e := loadStore(dir)
	if e != nil || restored.s.Devices[out.DeviceID].Performance == nil {
		t.Fatal(e)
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
