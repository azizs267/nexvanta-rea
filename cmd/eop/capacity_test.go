package main

import (
	"encoding/json"
	"math"
	"net/http"
	"testing"
	"time"
)

func capacityFixture(n time.Time, f func(int) int) (string, *StoredPerformance, []PerformanceSample) {
	id := uuid()
	h := []PerformanceSample{}
	for i := 0; i <= 72; i++ {
		h = append(h, PerformanceSample{n.Add(time.Duration(i-72) * time.Hour), 1000, 2000, f(i)})
	}
	return id, &StoredPerformance{PerformanceSnapshot{id, sourceFixture, n, []PerformanceSample{h[len(h)-1]}}, n}, h
}
func TestCapacityRising(t *testing.T) {
	n := time.Now().UTC()
	id, p, h := capacityFixture(n, func(i int) int { return 7360 + 20*i })
	r := capacityForecast(id, p, h, n)
	if r.Status != "projected_threshold" || !r.Warning || r.DaysToThreshold == nil || math.Abs(*r.DaysToThreshold-700.0/480) > 0.001 || r.Observations != 73 {
		t.Fatal(r)
	}
}
func TestCapacityInsufficient(t *testing.T) {
	n := time.Now().UTC()
	id, p, h := capacityFixture(n, func(i int) int { return 6000 + i*20 })
	for _, v := range [][]PerformanceSample{nil, h[40:], append(append([]PerformanceSample{}, h[:15]...), h[25:]...)} {
		r := capacityForecast(id, p, v, n)
		if r.Warning || r.Status != "insufficient_data" || r.DaysToThreshold != nil {
			t.Fatal(r)
		}
	}
}
func TestCapacityNoTrendAndUnstable(t *testing.T) {
	n := time.Now().UTC()
	for _, v := range []struct {
		f    func(int) int
		want string
	}{{func(i int) int { return 8000 }, "no_rising_trend"}, {func(i int) int { return 8000 - i*20 }, "no_rising_trend"}, {func(i int) int { return 6000 + i*20 + (i%2)*1000 }, "unstable_trend"}, {func(i int) int { return 5000 + i*2 }, "outside_warning_horizon"}} {
		id, p, h := capacityFixture(n, v.f)
		r := capacityForecast(id, p, h, n)
		if r.Warning || r.Status != v.want {
			t.Fatal(v.want, r)
		}
	}
}
func TestCapacityThresholdAndStaleness(t *testing.T) {
	n := time.Now().UTC()
	id, p, _ := capacityFixture(n, func(i int) int { return 9700 })
	r := capacityForecast(id, p, nil, n)
	if !r.Warning || r.Status != "threshold_reached" || r.DaysToThreshold != nil {
		t.Fatal(r)
	}
	for _, at := range []time.Time{n.Add(3 * time.Minute), n.Add(-time.Second)} {
		r = capacityForecast(id, p, nil, at)
		if r.Warning || r.Status != "stale_or_future" {
			t.Fatal(r)
		}
	}
}
func TestCapacityMergeBounded(t *testing.T) {
	n := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Minute)
	old := []PerformanceSample{}
	for i := 0; i < 337; i++ {
		old = append(old, PerformanceSample{n.Add(-time.Duration(i) * time.Hour), 1, 2, 3})
	}
	last := PerformanceSample{n.Add(time.Minute), 1, 2, 4}
	h, e := mergeCapacityHistory(old, []PerformanceSample{last}, n.Add(time.Minute))
	if e != nil || len(h) != 336 || h[len(h)-1].Disk != 4 {
		t.Fatal(len(h), e)
	}
	conflict := last
	conflict.Disk = 5
	if _, e = mergeCapacityHistory(h, []PerformanceSample{conflict}, n.Add(time.Minute)); e == nil {
		t.Fatal("conflict accepted")
	}
	if old[0].Disk != 3 {
		t.Fatal("mutated input")
	}
}
func TestCapacityAPIAndPersistence(t *testing.T) {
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
	if len(d.CapacityHistory) == 0 || !capacityForecast(out.DeviceID, d.Performance, d.CapacityHistory, n).Warning {
		t.Fatal("missing history")
	}
	url := s.URL + "/lab/capacity/" + out.DeviceID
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
	var r CapacityReport
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&r) != nil || r.Status != "threshold_reached" || !r.Warning {
		t.Fatal(resp.StatusCode, r)
	}
}
