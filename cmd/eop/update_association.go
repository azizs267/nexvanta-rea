package main

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"time"
)

type UpdateQuery struct {
	CohortQuery
	From string `json:"from_version"`
	To   string `json:"to_version"`
}

func parseUpdateQuery(raw string) (UpdateQuery, error) {
	if len(raw) > 2048 {
		return UpdateQuery{}, errors.New("query too large")
	}
	v, err := url.ParseQuery(raw)
	if err != nil || len(v) != 7 || len(v["from"]) != 1 || len(v["to"]) != 1 {
		return UpdateQuery{}, errors.New("seven unique query fields required")
	}
	from, to := v.Get("from"), v.Get("to")
	v.Del("from")
	v.Del("to")
	q, err := parseCohortQuery(v.Encode())
	if err != nil || from == to || !validSoftware(SoftwareTuple{Name: q.Name, Publisher: q.Publisher, Version: from}) || !validSoftware(SoftwareTuple{Name: q.Name, Publisher: q.Publisher, Version: to}) {
		return UpdateQuery{}, errors.New("invalid query or version pair")
	}
	return UpdateQuery{q, from, to}, nil
}

type UpdateCoverage struct {
	Registered int `json:"registered"`
	Disabled   int `json:"disabled"`
	Missing    int `json:"missing_required_snapshot"`
	Excluded   int `json:"excluded_invalid_stale_incomplete_mixed_or_late"`
	OtherPair  int `json:"other_or_ambiguous_version_pair"`
	Changed    int `json:"qualifying_changed_pair"`
	Stable     int `json:"qualifying_stable_pair"`
}

type UpdateKey struct {
	Source string `json:"source"`
	CPUs   int `json:"process_visible_logical_cpus"`
	RAM    uint64 `json:"os_visible_ram_bytes"`
	Volume uint64 `json:"os_volume_caller_total_bytes"`
}

type UpdateCounts struct {
	Reporting    int `json:"qualifying_devices"`
	WindowMarker int `json:"devices_with_window_marker"`
	Earlier      int `json:"devices_with_earlier_observed_marker"`
	WindowOnly   int `json:"devices_with_window_marker_and_no_earlier_marker_in_snapshot"`
}

type UpdateGroup struct {
	UpdateKey
	Changed       UpdateCounts `json:"observed_from_to"`
	Stable        UpdateCounts `json:"observed_from_from"`
	Comparable    bool `json:"comparable"`
	Association   bool `json:"descriptive_association"`
}

type UpdateReport struct {
	AsOf        time.Time `json:"as_of"`
	WindowStart time.Time `json:"window_start"`
	Query       UpdateQuery `json:"query"`
	Status      string `json:"status"`
	Coverage    UpdateCoverage `json:"coverage"`
	Groups      []UpdateGroup `json:"groups"`
	TotalGroups int `json:"total_groups"`
	Limitation  string `json:"limitation"`
}

func uniqueRegistration(s SoftwareSnapshot, q UpdateQuery) (string, bool) {
	version, n := "", 0
	for _, t := range s.Software {
		if t.Name == q.Name && t.Publisher == q.Publisher {
			version = t.Version
			n++
		}
	}
	return version, n == 1
}

// A comparison of observations, not a verified update or causal regression.
// Requiring both collection and receipt before the window avoids using a
// registration observed after the selected event window as prior exposure.
func makeUpdateReport(devices map[string]Device, q UpdateQuery, now time.Time) UpdateReport {
	cutoff := now.Add(-cohortWindow)
	r := UpdateReport{AsOf: now, WindowStart: cutoff, Query: q, Status: "insufficient_comparison", Coverage: UpdateCoverage{Registered: len(devices)}, Groups: []UpdateGroup{}, Limitation: "Client-reported registration pairs, exact capacity groups and bounded Application snapshots. The operator-selected executable and registration are not verified product identity. Both registration observations precede the window; actual installation time, unchanged workload, configuration continuity and complete log coverage are unknown. Window-only means no earlier matching marker in this snapshot, not new onset. Stable means same observed version twice, not uninterrupted installation. Shares are descriptive, not incidence rates, statistical significance, causal regression or verified vulnerability. No notification or remediation."}
	if len(devices) > cohortMaxDevices {
		r.Status = "scan_limit_exceeded"
		return r
	}
	groups := map[UpdateKey]*UpdateGroup{}
	for id, d := range devices {
		if d.Disabled {
			r.Coverage.Disabled++
			continue
		}
		if d.Inventory == nil || d.Software == nil || d.PreviousSoftware == nil || d.Application == nil {
			r.Coverage.Missing++
			continue
		}
		i, p, s, a := d.Inventory, d.PreviousSoftware, d.Software, d.Application
		iv, pv, sv, av := i.Snapshot, p.Snapshot, s.Snapshot, a.Snapshot
		if id != d.ID || id != iv.DeviceID || id != pv.DeviceID || id != sv.DeviceID || id != av.DeviceID ||
			!pv.Complete || !sv.Complete || av.Truncated ||
			!cohortFresh(iv.CollectedAt, i.ReceivedAt, now, inventoryFresh) ||
			!cohortFresh(pv.CollectedAt, p.ReceivedAt, now, softwareFresh) ||
			!cohortFresh(sv.CollectedAt, s.ReceivedAt, now, softwareFresh) ||
			!cohortFresh(av.CollectedAt, a.ReceivedAt, now, cohortAppFresh) ||
			i.ReceivedAt.After(cutoff) || s.ReceivedAt.After(cutoff) ||
			!sv.CollectedAt.After(pv.CollectedAt) || !s.ReceivedAt.After(p.ReceivedAt) ||
			!av.CollectedAt.After(cutoff) ||
			validateInventory(iv, i.ReceivedAt) != nil || !validStoredSoftware(p, id) ||
			!validStoredSoftware(s, id) || validateApplication(av, a.ReceivedAt) != nil {
			r.Coverage.Excluded++
			continue
		}
		source := "native"
		if iv.Source == sourceFixture && pv.Source == sourceFixture && sv.Source == sourceFixture && av.Source == sourceFixture {
			source = "synthetic"
		} else if iv.Source != inventoryWindows || pv.Source != softwareWindows || sv.Source != softwareWindows || av.Source != sourceApplication {
			r.Coverage.Excluded++
			continue
		}
		before, bok := uniqueRegistration(pv, q)
		after, aok := uniqueRegistration(sv, q)
		if !bok || !aok || before != q.From || (after != q.From && after != q.To) {
			r.Coverage.OtherPair++
			continue
		}
		k := UpdateKey{source, iv.VisibleLogicalCPUs, iv.OSVisibleRAMBytes, iv.OSVolumeCallerTotalBytes}
		g := groups[k]
		if g == nil {
			g = &UpdateGroup{UpdateKey: k}
			groups[k] = g
		}
		count := &g.Stable
		if after == q.To {
			count = &g.Changed
			r.Coverage.Changed++
		} else {
			r.Coverage.Stable++
		}
		count.Reporting++
		earlier, window := false, false
		for _, e := range av.Events {
			if applicationKind(e.Provider, e.EventID) != "crash_marker" || e.App != q.App || e.Module != q.Module || e.Exception != q.Exception || e.At.After(av.CollectedAt) {
				continue
			}
			if e.At.Before(cutoff) {
				earlier = true
			} else {
				window = true
			}
		}
		if earlier {
			count.Earlier++
		}
		if window {
			count.WindowMarker++
			if !earlier {
				count.WindowOnly++
			}
		}
	}
	for _, g := range groups {
		a, b, c, d := int64(g.Changed.WindowOnly), int64(g.Changed.Reporting), int64(g.Stable.WindowOnly), int64(g.Stable.Reporting)
		g.Comparable = b >= cohortMin && d >= cohortMin
		g.Association = g.Comparable && a >= cohortMin && a*d >= 2*c*b && 5*(a*d-c*b) >= b*d
		if g.Comparable && r.Status == "insufficient_comparison" {
			r.Status = "comparison_available"
		}
		if g.Association {
			r.Status = "descriptive_association_observed"
		}
		r.Groups = append(r.Groups, *g)
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.Association != b.Association { return a.Association }
		if a.Comparable != b.Comparable { return a.Comparable }
		if a.Changed.WindowOnly != b.Changed.WindowOnly { return a.Changed.WindowOnly > b.Changed.WindowOnly }
		if a.Source != b.Source { return a.Source < b.Source }
		if a.CPUs != b.CPUs { return a.CPUs < b.CPUs }
		if a.RAM != b.RAM { return a.RAM < b.RAM }
		return a.Volume < b.Volume
	})
	r.TotalGroups = len(r.Groups)
	if len(r.Groups) > cohortMaxGroups { r.Groups = r.Groups[:cohortMaxGroups] }
	return r
}

func (a *app) getUpdateAssociations(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) { return }
	q, err := parseUpdateQuery(r.URL.RawQuery)
	if err != nil { fail(w, 400, "invalid update association query"); return }
	a.s.mu.Lock()
	report := makeUpdateReport(a.s.s.Devices, q, time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w, 200, report)
}
