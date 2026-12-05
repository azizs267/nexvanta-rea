package main

import (
	"net/http"
	"sort"
	"time"
)

const (
	fleetWindow     = time.Hour
	fleetFresh      = 15 * time.Minute
	fleetMinDevices = 3
	fleetMaxDevices = 10000 // lab scan guard, not a scalability claim
	fleetMaxGroups  = 50
	fleetMaxListed  = 100
)

type FleetCoverage struct {
	Registered int `json:"registered"`
	Disabled   int `json:"disabled"`
	Missing    int `json:"missing_application_snapshot"`
	Excluded   int `json:"excluded_snapshot"`
	Native     int `json:"qualifying_native"`
	Synthetic  int `json:"qualifying_synthetic"`
}
type FleetGroup struct {
	Source    string    `json:"source"`
	App       string    `json:"app"`
	Module    string    `json:"module"`
	Exception string    `json:"exception"`
	Affected  int       `json:"affected_devices"`
	Reporting int       `json:"qualifying_source_devices"`
	Devices   []string  `json:"device_ids_sample"`
	FirstAt   time.Time `json:"first_marker_at"`
	LastAt    time.Time `json:"last_marker_at"`
	RootCause string    `json:"root_cause"`
}
type FleetReport struct {
	AsOf           time.Time     `json:"as_of"`
	WindowSeconds  int           `json:"window_seconds"`
	MinDevices     int           `json:"minimum_affected_devices"`
	Status         string        `json:"status"`
	Coverage       FleetCoverage `json:"coverage"`
	Groups         []FleetGroup  `json:"groups"`
	MatchingGroups int           `json:"matching_groups"`
	Limitation     string        `json:"limitation"`
}
type fleetKey struct{ source, app, module, exception string }

// Counts distinct reporting devices, not events or incident IDs. The denominator
// is snapshot coverage, never the number of installations or exposed devices.
func makeFleetReport(devices map[string]Device, now time.Time) FleetReport {
	return scanFleetReport(devices, now, fleetMaxGroups)
}

func scanFleetReport(devices map[string]Device, now time.Time, limit int) FleetReport {
	r := FleetReport{AsOf: now, WindowSeconds: int(fleetWindow.Seconds()), MinDevices: fleetMinDevices, Status: "no_qualifying_cluster", Coverage: FleetCoverage{Registered: len(devices)}, Groups: []FleetGroup{}, Limitation: "Latest bounded Application snapshots only; source labels are self-reported. Common exact crash signatures are not proof of common cause, regression, or incident rate. Missing or excluded endpoints are not healthy. Denominator is qualifying source snapshots, not application installations. This report is read-only; fleet incident evaluation is performed on accepted application ingestion. No remediation is triggered."}
	if len(devices) > fleetMaxDevices {
		r.Status = "scan_limit_exceeded"
		return r
	}
	groups := map[fleetKey]*FleetGroup{}
	ids := make([]string, 0, len(devices))
	for id := range devices {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		d := devices[id]
		if d.Disabled {
			r.Coverage.Disabled++
			continue
		}
		if d.Application == nil {
			r.Coverage.Missing++
			continue
		}
		s := d.Application.Snapshot
		received := d.Application.ReceivedAt
		if id != d.ID || id != s.DeviceID || s.Truncated || s.CollectedAt.After(now) || now.Sub(s.CollectedAt) > fleetFresh || received.IsZero() || received.After(now) || now.Sub(received) > fleetFresh || validateApplication(s, received) != nil {
			r.Coverage.Excluded++
			continue
		}
		if s.Source == sourceApplication {
			r.Coverage.Native++
		} else {
			r.Coverage.Synthetic++
		}
		seen := map[fleetKey]bool{}
		for _, e := range s.Events {
			if applicationKind(e.Provider, e.EventID) != "crash_marker" || !safeName(e.App) || !safeName(e.Module) || !exceptionRE.MatchString(e.Exception) || e.At.Before(now.Add(-fleetWindow)) || e.At.After(s.CollectedAt) {
				continue
			}
			k := fleetKey{s.Source, e.App, e.Module, e.Exception}
			g := groups[k]
			if g == nil {
				g = &FleetGroup{Source: k.source, App: k.app, Module: k.module, Exception: k.exception, Devices: []string{}, FirstAt: e.At, LastAt: e.At, RootCause: "unknown"}
				groups[k] = g
			}
			if e.At.Before(g.FirstAt) {
				g.FirstAt = e.At
			}
			if e.At.After(g.LastAt) {
				g.LastAt = e.At
			}
			if !seen[k] {
				seen[k] = true
				g.Affected++
				if len(g.Devices) < fleetMaxListed {
					g.Devices = append(g.Devices, id)
				}
			}
		}
	}
	for _, g := range groups {
		if g.Affected < fleetMinDevices {
			continue
		}
		if g.Source == sourceApplication {
			g.Reporting = r.Coverage.Native
		} else {
			g.Reporting = r.Coverage.Synthetic
		}
		r.Groups = append(r.Groups, *g)
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.Affected != b.Affected {
			return a.Affected > b.Affected
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		if a.App != b.App {
			return a.App < b.App
		}
		if a.Module != b.Module {
			return a.Module < b.Module
		}
		return a.Exception < b.Exception
	})
	r.MatchingGroups = len(r.Groups)
	if limit > 0 && len(r.Groups) > limit {
		r.Groups = r.Groups[:limit]
	}
	if r.MatchingGroups > 0 {
		r.Status = "common_signature_observed"
	} else if r.Coverage.Native < fleetMinDevices && r.Coverage.Synthetic < fleetMinDevices {
		r.Status = "insufficient_coverage"
	}
	return r
}

func (a *app) getFleet(w http.ResponseWriter, r *http.Request) {
	if !a.admin(w, r) {
		return
	}
	a.s.mu.Lock()
	report := makeFleetReport(a.s.s.Devices, time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w, 200, report)
}
