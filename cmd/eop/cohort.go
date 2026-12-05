package main

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"time"
)

const (
	cohortWindow     = time.Hour
	cohortAppFresh   = 15 * time.Minute
	cohortMin        = 3
	cohortMaxDevices = 10000
	cohortMaxGroups  = 50
)

type CohortQuery struct {
	Name      string `json:"software_name"`
	Publisher string `json:"publisher"`
	App       string `json:"app"`
	Module    string `json:"module"`
	Exception string `json:"exception"`
}

func parseCohortQuery(raw string) (CohortQuery, error) {
	if len(raw) > 2048 {
		return CohortQuery{}, errors.New("query too large")
	}
	v, e := url.ParseQuery(raw)
	if e != nil || len(v) != 5 {
		return CohortQuery{}, errors.New("five query fields required")
	}
	for _, k := range []string{"name", "publisher", "app", "module", "exception"} {
		if len(v[k]) != 1 {
			return CohortQuery{}, errors.New("exactly one value per field required")
		}
	}
	q := CohortQuery{v.Get("name"), v.Get("publisher"), v.Get("app"), v.Get("module"), v.Get("exception")}
	if !validSoftware(SoftwareTuple{Name: q.Name, Publisher: q.Publisher, Version: "1"}) || !safeName(q.App) || !safeName(q.Module) || !exceptionRE.MatchString(q.Exception) {
		return CohortQuery{}, errors.New("invalid query fields")
	}
	return q, nil
}

type CohortCoverage struct {
	Registered      int `json:"registered"`
	Disabled        int `json:"disabled"`
	Missing         int `json:"missing_required_snapshot"`
	Excluded        int `json:"excluded_invalid_stale_incomplete_or_mixed"`
	NoUniqueVersion int `json:"no_unique_matching_registration"`
	Native          int `json:"qualifying_native"`
	Synthetic       int `json:"qualifying_synthetic"`
}
type CohortKey struct {
	Source  string `json:"source"`
	Version string `json:"observed_version"`
	CPUs    int    `json:"process_visible_logical_cpus"`
	RAM     uint64 `json:"os_visible_ram_bytes"`
	Volume  uint64 `json:"os_volume_caller_total_bytes"`
}
type CohortGroup struct {
	CohortKey
	Reporting      int  `json:"qualifying_devices"`
	Affected       int  `json:"devices_with_selected_marker"`
	OtherReporting int  `json:"other_same_source_qualifying_devices"`
	OtherAffected  int  `json:"other_same_source_devices_with_marker"`
	Concentration  bool `json:"descriptive_concentration"`
}
type CohortReport struct {
	AsOf        time.Time      `json:"as_of"`
	Query       CohortQuery    `json:"query"`
	Status      string         `json:"status"`
	Coverage    CohortCoverage `json:"coverage"`
	Groups      []CohortGroup  `json:"groups"`
	TotalGroups int            `json:"total_groups"`
	Limitation  string         `json:"limitation"`
}

func cohortFresh(collected, received, now time.Time, age time.Duration) bool {
	return !collected.IsZero() && !received.IsZero() && !collected.After(received) && !received.After(now) && now.Sub(collected) <= age && now.Sub(received) <= age
}

// Compare observed configurations, not verified installation populations. Inventory
// must predate the marker window, but configuration continuity is not established.
func makeCohortReport(devices map[string]Device, q CohortQuery, now time.Time) CohortReport {
	r := CohortReport{AsOf: now, Query: q, Status: "insufficient_coverage", Coverage: CohortCoverage{Registered: len(devices)}, Groups: []CohortGroup{}, Limitation: "Exact, client-reported capacity and registration tuples; inventory predates the one-hour marker window but continuity is unknown. Operator-selected registration and executable are not a verified product mapping. Qualifying snapshot share, not incidence rate or statistical significance. Missing/excluded devices are not healthy. No common cause, verified upgrade, regression, vulnerability or alert inferred. Native and synthetic evidence separated."}
	if len(devices) > cohortMaxDevices {
		r.Status = "scan_limit_exceeded"
		return r
	}
	groups := map[CohortKey]*CohortGroup{}
	totals := map[string][2]int{}
	cutoff := now.Add(-cohortWindow)
	for id, d := range devices {
		if d.Disabled {
			r.Coverage.Disabled++
			continue
		}
		if d.Inventory == nil || d.Software == nil || d.Application == nil {
			r.Coverage.Missing++
			continue
		}
		i, s, a := d.Inventory, d.Software, d.Application
		iv, sv, av := i.Snapshot, s.Snapshot, a.Snapshot
		if id != d.ID || id != iv.DeviceID || id != sv.DeviceID || id != av.DeviceID || !sv.Complete || av.Truncated || !cohortFresh(iv.CollectedAt, i.ReceivedAt, now, inventoryFresh) || !cohortFresh(sv.CollectedAt, s.ReceivedAt, now, softwareFresh) || !cohortFresh(av.CollectedAt, a.ReceivedAt, now, cohortAppFresh) || iv.CollectedAt.After(cutoff) || sv.CollectedAt.After(cutoff) || i.ReceivedAt.After(cutoff) || s.ReceivedAt.After(cutoff) || validateInventory(iv, i.ReceivedAt) != nil || validateSoftware(sv, s.ReceivedAt) != nil || validateApplication(av, a.ReceivedAt) != nil {
			r.Coverage.Excluded++
			continue
		}
		source := "native"
		if av.Source == sourceFixture && iv.Source == sourceFixture && sv.Source == sourceFixture {
			source = "synthetic"
		} else if av.Source != sourceApplication || iv.Source != inventoryWindows || sv.Source != softwareWindows {
			r.Coverage.Excluded++
			continue
		}
		ver := ""
		matches := 0
		for _, t := range sv.Software {
			if t.Name == q.Name && t.Publisher == q.Publisher {
				matches++
				ver = t.Version
			}
		}
		if matches != 1 {
			r.Coverage.NoUniqueVersion++
			continue
		}
		if source == "native" {
			r.Coverage.Native++
		} else {
			r.Coverage.Synthetic++
		}
		k := CohortKey{source, ver, iv.VisibleLogicalCPUs, iv.OSVisibleRAMBytes, iv.OSVolumeCallerTotalBytes}
		g := groups[k]
		if g == nil {
			g = &CohortGroup{CohortKey: k}
			groups[k] = g
		}
		g.Reporting++
		v := totals[source]
		v[0]++
		for _, e := range av.Events {
			if applicationKind(e.Provider, e.EventID) == "crash_marker" && e.App == q.App && e.Module == q.Module && e.Exception == q.Exception && !e.At.Before(cutoff) && !e.At.After(av.CollectedAt) {
				g.Affected++
				v[1]++
				break
			}
		}
		totals[source] = v
	}
	for _, g := range groups {
		v := totals[g.Source]
		g.OtherReporting = v[0] - g.Reporting
		g.OtherAffected = v[1] - g.Affected
		// Descriptive heuristic only: >=3 affected; >=3 comparator devices;
		// >=2x share and >=20 percentage point difference. Integer cross products.
		a, b, c, d := int64(g.Affected), int64(g.Reporting), int64(g.OtherAffected), int64(g.OtherReporting)
		g.Concentration = a >= cohortMin && d >= cohortMin && a*d >= 2*c*b && 5*(a*d-c*b) >= b*d
		r.Groups = append(r.Groups, *g)
		if g.Reporting >= cohortMin && g.OtherReporting >= cohortMin {
			r.Status = "comparison_available"
		}
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.Concentration != b.Concentration {
			return a.Concentration
		}
		if a.Affected != b.Affected {
			return a.Affected > b.Affected
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.Version != b.Version {
			return a.Version < b.Version
		}
		if a.CPUs != b.CPUs {
			return a.CPUs < b.CPUs
		}
		if a.RAM != b.RAM {
			return a.RAM < b.RAM
		}
		return a.Volume < b.Volume
	})
	r.TotalGroups = len(r.Groups)
	if len(r.Groups) > cohortMaxGroups {
		r.Groups = r.Groups[:cohortMaxGroups]
	}
	return r
}
func (a *app) getCohorts(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	q, e := parseCohortQuery(r.URL.RawQuery)
	if e != nil {
		fail(w, 400, "invalid cohort query")
		return
	}
	a.s.mu.Lock()
	out := makeCohortReport(a.s.s.Devices, q, time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w, 200, out)
}
