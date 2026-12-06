package main

import (
	"html/template"
	"net/http"
	"time"
)

type ManagementCoverage struct {
	Stream string `json:"stream"`
	Native int `json:"fresh_native_reported"`
	Synthetic int `json:"fresh_synthetic"`
	Missing int `json:"missing"`
	Stale int `json:"stale_or_future"`
	Invalid int `json:"invalid"`
	Incomplete int `json:"incomplete"`
}

func (c *ManagementCoverage) add(s string) {
	switch s {
	case "native": c.Native++
	case "synthetic": c.Synthetic++
	case "missing": c.Missing++
	case "stale": c.Stale++
	case "incomplete": c.Incomplete++
	default: c.Invalid++
	}
}

type ManagementCounts struct {
	Source string `json:"source_class"`
	CapacityOpen int `json:"capacity_open"`
	CapacityHigh int `json:"capacity_high"`
	CapacityCleared int `json:"capacity_warning_cleared_history"`
	DiagnosticOpen int `json:"diagnostic_not_closed"`
	DiagnosticHigh int `json:"diagnostic_high_not_closed"`
	AwaitingVerification int `json:"diagnostic_awaiting_verification"`
	QuietWindow int `json:"diagnostic_quiet_window_observed"`
	Recurrence int `json:"diagnostic_recurrence_observed"`
	ClosedUnverified int `json:"diagnostic_closed_unverified"`
	DisabledDeviceOpen int `json:"open_device_incident_records_on_disabled_devices"`
	FleetOpen int `json:"fleet_open"`
	FleetHigh int `json:"fleet_high"`
	FleetSupported int `json:"fleet_currently_supported"`
	NotificationPending int `json:"retained_notification_pending"`
	NotificationFailed int `json:"retained_notification_failed"`
	NotificationAccepted int `json:"retained_notification_receiver_accepted"`
	NotificationOther int `json:"retained_notification_other_status"`
}

type ManagementReport struct {
	AsOf time.Time `json:"as_of"`
	Status string `json:"status"`
	Registered int `json:"registered_devices"`
	Disabled int `json:"disabled_devices"`
	Enabled int `json:"enabled_devices"`
	HeartbeatRecent int `json:"recent_heartbeat"`
	HeartbeatMissing int `json:"missing_heartbeat"`
	HeartbeatStale int `json:"stale_or_future_heartbeat"`
	Coverage []ManagementCoverage `json:"coverage"`
	Counts []ManagementCounts `json:"counts_by_source"`
	FleetScanStatus string `json:"fleet_scan_status"`
	LastFleetEvaluation *FleetEvaluation `json:"last_fleet_evaluation,omitempty"`
	Limitation string `json:"limitation"`
}

func managementSource(source string) string {
	switch source {
	case sourceFixture: return "synthetic"
	case sourceWindows, sourceApplication, performanceWindows, inventoryWindows, driverWindows, softwareWindows: return "native"
	default: return "unknown"
	}
}

// Classify each enabled device into exactly one status per stream. Native
// means self-reported source, not attestation. Completeness is restricted scope.
func managementQuality(source, native string, collected, received, now time.Time, age time.Duration, valid, complete bool) string {
	if !valid || collected.IsZero() || received.IsZero() || (source != sourceFixture && source != native) { return "invalid" }
	if collected.After(received) || received.After(now) || now.Sub(collected)>age || now.Sub(received)>age { return "stale" }
	if !complete { return "incomplete" }
	return managementSource(source)
}

func managementEventsCurrent(events []ReliabilityEvent, at time.Time) bool {
	for _, e := range events { if e.At.After(at) { return false } }
	return true
}

func managementDeviceCoverage(d Device, now time.Time) [6]string {
	out := [6]string{"missing","missing","missing","missing","missing","missing"}
	if p:=d.Performance; p!=nil {
		s:=p.Snapshot
		valid:=s.DeviceID==d.ID && validatePerformance(s,p.ReceivedAt)==nil
		out[0]=managementQuality(s.Source,performanceWindows,s.CollectedAt,p.ReceivedAt,now,2*time.Minute,valid,true)
		if valid && (out[0]=="native" || out[0]=="synthetic") && now.Sub(s.Samples[len(s.Samples)-1].At)>2*time.Minute { out[0]="stale" }
	}
	if p:=d.Reliability; p!=nil {
		s:=p.Snapshot
		out[1]=managementQuality(s.Source,sourceWindows,s.CollectedAt,p.ReceivedAt,now,15*time.Minute,s.DeviceID==d.ID && validateSnapshot(s,p.ReceivedAt)==nil && managementEventsCurrent(s.Events,s.CollectedAt),!s.Truncated)
	}
	if p:=d.Application; p!=nil {
		s:=p.Snapshot
		out[2]=managementQuality(s.Source,sourceApplication,s.CollectedAt,p.ReceivedAt,now,15*time.Minute,s.DeviceID==d.ID && validateApplication(s,p.ReceivedAt)==nil && managementEventsCurrent(s.Events,s.CollectedAt),!s.Truncated)
	}
	if p:=d.Inventory; p!=nil {
		s:=p.Snapshot
		out[3]=managementQuality(s.Source,inventoryWindows,s.CollectedAt,p.ReceivedAt,now,inventoryFresh,s.DeviceID==d.ID && validateInventory(s,p.ReceivedAt)==nil,true)
	}
	if p:=d.Drivers; p!=nil {
		s:=p.Snapshot
		out[4]=managementQuality(s.Source,driverWindows,s.CollectedAt,p.ReceivedAt,now,driverFresh,s.DeviceID==d.ID && validateDrivers(s,p.ReceivedAt)==nil,s.Complete)
	}
	if p:=d.Software; p!=nil {
		s:=p.Snapshot
		out[5]=managementQuality(s.Source,softwareWindows,s.CollectedAt,p.ReceivedAt,now,softwareFresh,s.DeviceID==d.ID && validateSoftware(s,p.ReceivedAt)==nil,s.Complete)
	}
	return out
}

func makeManagementReport(s State, now time.Time) ManagementReport {
	r:=ManagementReport{AsOf:now, Status:"observation_summary", Registered:len(s.Devices), Coverage:[]ManagementCoverage{}, Counts:[]ManagementCounts{}, FleetScanStatus:"not_evaluated", Limitation:"Point-in-time aggregate of bounded lab records, not a system-health score or SLA. Heartbeat is presence only. Coverage counts enabled devices, excludes disabled; source labels are self-reported. Native and synthetic are separate per stream and incident; source does not establish attestation or device-wide identity. Missing, stale or incomplete evidence is not healthy. Incident totals count records, not unique affected devices; scopes overlap. Open and high are recorded statuses, not verified current risk. Cleared warnings, quiet windows and closed-unverified episodes do not verify fixes. Receiver accepted is not human delivery; retained queue counts are not lifetime totals. No vulnerability or business impact score."}
	if len(s.Devices)>fleetMaxDevices {
		r.Status="scan_limit_exceeded"
		return r
	}
	for _, name:=range []string{"performance","system_events","application_events","hardware_inventory","driver_inventory","software_inventory"} { r.Coverage=append(r.Coverage,ManagementCoverage{Stream:name}) }
	m:=map[string]*ManagementCounts{}
	for _, source:=range []string{"native","synthetic","unknown"} { m[source]=&ManagementCounts{Source:source} }
	for _, d:=range s.Devices {
		if d.Disabled { r.Disabled++ } else {
			r.Enabled++
			switch {
			case d.LastSeen==nil || d.LastSeen.IsZero(): r.HeartbeatMissing++
			case d.LastSeen.After(now) || now.Sub(*d.LastSeen)>staleAfter: r.HeartbeatStale++
			default: r.HeartbeatRecent++
			}
			for j, quality:=range managementDeviceCoverage(d,now) { r.Coverage[j].add(quality) }
		}
		if v:=d.CapacityIncident; v!=nil {
			c:=m[managementSource(v.Source)]
			c.CapacityOpen++
			if v.Severity=="high" { c.CapacityHigh++ }
			if d.Disabled { c.DisabledDeviceOpen++ }
		}
		for _, v:=range d.CapacityIncidentHistory {
			if v.Status=="warning_cleared" { m[managementSource(v.Source)].CapacityCleared++ }
		}
		for _, v:=range d.DiagnosticIncidents {
			c:=m[managementSource(v.Source)]
			if v.Status=="closed_unverified" { c.ClosedUnverified++; continue }
			c.DiagnosticOpen++
			if v.Severity=="high" { c.DiagnosticHigh++ }
			if d.Disabled { c.DisabledDeviceOpen++ }
			if v.Status=="awaiting_verification" {
				c.AwaitingVerification++
				switch recoveryView(v,d,now) {
				case "quiet_window_observed": c.QuietWindow++
				case "recurrence_observed": c.Recurrence++
				}
			}
		}
	}
	f:=makeFleetIncidentReport(s,now)
	r.FleetScanStatus=f.CurrentScanStatus
	r.LastFleetEvaluation=f.LastEvaluation
	for _, v:=range f.Incidents {
		c:=m[managementSource(v.Opening.Source)]
		if v.Status=="open" {
			c.FleetOpen++
			if v.Severity=="high" { c.FleetHigh++ }
			if v.EvidenceState=="currently_supported" { c.FleetSupported++ }
		}
	}
	for _, v:=range s.Notifications {
		c:=m[managementSource(v.Source)]
		switch v.Status {
		case "pending": c.NotificationPending++
		case "failed": c.NotificationFailed++
		case "delivered": c.NotificationAccepted++
		default: c.NotificationOther++
		}
	}
	for _, source:=range []string{"native","synthetic","unknown"} { r.Counts=append(r.Counts,*m[source]) }
	return r
}

func (a *app) readManagement(w http.ResponseWriter,r *http.Request) (ManagementReport,bool) {
	if !a.admin(w,r) { return ManagementReport{},false }
	a.s.mu.Lock()
	out:=makeManagementReport(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}
func (a *app) getManagement(w http.ResponseWriter,r *http.Request) {
	if v,ok:=a.readManagement(w,r);ok { jsonOut(w,200,v) }
}
var managementTemplate=template.Must(template.New("management").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Operational evidence summary</title><style>body{font:16px system-ui;max-width:1200px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%;margin:1rem 0}td,th{text-align:left;padding:.45rem;border-bottom:1px solid #ddd}th{background:#e8edf4}.scroll{overflow:auto}p{line-height:1.5}</style><a href="/lab/operations-center-report">Operations center</a> · <a href="/">Presence dashboard</a> · <a href="/lab/management">JSON</a> · <a href="/lab/fleet-proactive-report">Fleet proactive review</a> · <a href="/lab/diagnostic-assistant">Diagnostic assistant</a><h1>Operational evidence summary</h1><p>{{.AsOf}} · {{.Status}}</p><p>{{.Limitation}}</p><h2>Registered devices</h2><p>Registered {{.Registered}} · Enabled {{.Enabled}} · Disabled {{.Disabled}}. Recent heartbeat {{.HeartbeatRecent}} · Missing {{.HeartbeatMissing}} · Stale/future {{.HeartbeatStale}}.</p><h2>Enabled-device telemetry coverage</h2><div class="scroll"><table><tr><th>Stream</th><th>Fresh native reported</th><th>Fresh synthetic</th><th>Missing</th><th>Stale/future</th><th>Invalid</th><th>Incomplete</th></tr>{{range .Coverage}}<tr><td>{{.Stream}}</td><td>{{.Native}}</td><td>{{.Synthetic}}</td><td>{{.Missing}}</td><td>{{.Stale}}</td><td>{{.Invalid}}</td><td>{{.Incomplete}}</td></tr>{{end}}</table></div><h2>Recorded incidents and retained notifications</h2><div class="scroll"><table><tr><th>Source</th><th>Capacity open / high</th><th>Diagnostic not closed / high</th><th>Awaiting verification</th><th>Quiet window / recurrence</th><th>Closed unverified</th><th>Fleet open / high / supported</th><th>Pending / failed / receiver accepted</th></tr>{{range .Counts}}<tr><td>{{.Source}}</td><td>{{.CapacityOpen}} / {{.CapacityHigh}}</td><td>{{.DiagnosticOpen}} / {{.DiagnosticHigh}}</td><td>{{.AwaitingVerification}}</td><td>{{.QuietWindow}} / {{.Recurrence}}</td><td>{{.ClosedUnverified}}</td><td>{{.FleetOpen}} / {{.FleetHigh}} / {{.FleetSupported}}</td><td>{{.NotificationPending}} / {{.NotificationFailed}} / {{.NotificationAccepted}}</td></tr>{{end}}</table></div><p>Fleet scan: {{.FleetScanStatus}}{{with .LastFleetEvaluation}} · Last evaluation {{.At}} · Suppressed new groups {{.SuppressedNewGroups}}{{end}}.</p><p>Authorized detail: <a href="/lab/incidents">capacity incidents</a> · <a href="/lab/diagnostic-incidents">diagnostic incidents</a> · <a href="/lab/fleet-incidents">fleet incidents</a> · <a href="/lab/security-incidents-report">security review workbench</a> · <a href="/lab/security-dashboard-report">Unified security intelligence</a> · <a href="/lab/notifications">notification records</a>.</p></html>`))
func (a *app) managementPage(w http.ResponseWriter,r *http.Request) {
	if v,ok:=a.readManagement(w,r);ok {
		w.Header().Set("Content-Type","text/html; charset=utf-8")
		_ = managementTemplate.Execute(w,v)
	}
}
