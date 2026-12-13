package main

import (
	"html/template"
	"net/http"
	"sort"
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

const fleetProactiveQueueLimit = 100
const fleetProactiveSampleLimit = 10

type FleetProactiveGroup struct {
	Rule string `json:"rule"`
	SourceClass string `json:"source_class"`
	Devices int `json:"distinct_current_devices"`
	DeviceSample []string `json:"device_id_sample"`
	Recommendation string `json:"recommendation"`
}

type FleetProactiveQueueRow struct {
	DeviceID string `json:"device_id"`
	SourceClass string `json:"source_class"`
	Priority string `json:"review_priority"`
	Rules []string `json:"current_rules"`
}

type FleetProactiveSource struct {
	SourceClass string `json:"source_class"`
	Eligible int `json:"devices_with_any_eligible_warning_stream"`
	Current int `json:"devices_with_current_signals"`
	HistoricalOnly int `json:"devices_with_history_but_no_current_signal"`
	HistoryRecords int `json:"retained_warning_records"`
	Groups []FleetProactiveGroup `json:"groups"`
	Queue []FleetProactiveQueueRow `json:"review_queue"`
	Omitted int `json:"queue_rows_omitted"`
}

type FleetProactiveReport struct {
	AsOf time.Time `json:"as_of"`
	Status string `json:"status"`
	Registered int `json:"registered_devices"`
	Enabled int `json:"enabled_devices"`
	Disabled int `json:"disabled_devices"`
	InvalidIdentity int `json:"invalid_identity_devices"`
	Current int `json:"distinct_devices_with_current_signals"`
	NoCurrent int `json:"eligible_devices_without_current_signals"`
	Unavailable int `json:"devices_without_eligible_warning_stream"`
	Coverage []ManagementCoverage `json:"coverage"`
	Sources []FleetProactiveSource `json:"sources"`
	DiagnosticClusters *restartknowledge.FleetClusterReview `json:"diagnostic_clusters,omitempty"`
	MaintenanceOutcomes *restartknowledge.FleetOutcomeReport `json:"maintenance_outcomes,omitempty"`
	MaintenanceEscalation *restartknowledge.FleetEscalation `json:"maintenance_escalation,omitempty"`
	Accountability *restartknowledge.FleetAccountabilityReport `json:"accountability,omitempty"`
	Readiness *restartknowledge.FleetReadinessReport `json:"investigation_readiness,omitempty"`
	Coordination *restartknowledge.FleetCoordination `json:"investigation_coordination,omitempty"`
	Workload *restartknowledge.FleetInvestigationWorkload `json:"investigation_workload,omitempty"`
	HypothesisGaps *restartknowledge.FleetHypothesisGaps `json:"hypothesis_evidence_gaps,omitempty"`
	GapDecisions *restartknowledge.FleetGapDecisions `json:"evidence_gap_decision_monitoring,omitempty"`
	Limitation string `json:"limitation"`
}

func makeFleetProactive(s State,now time.Time) FleetProactiveReport {
	r:=FleetProactiveReport{AsOf:now,Status:"review_summary",Registered:len(s.Devices),Coverage:[]ManagementCoverage{},Sources:[]FleetProactiveSource{},Limitation:"Current signals from eligible bounded snapshots only; not a failure probability, confirmed common cause or health score. Rule groups overlap; native-reported and synthetic source counts can overlap on the same endpoint. Source labels are assertions. Historical records do not prove current issues or recovery. Review order: reached capacity threshold, recurrence markers, then other pressure or conditional capacity estimates; not calibrated severity. Maximum 100 queue rows per source and 10 example IDs per rule. Existing exact application signature fleet reports are separate. No new notifications, background scan or automatic remediation."}
	if len(s.Devices)>fleetMaxDevices {r.Status="scan_limit_exceeded";return r}
	clusters:=makeFleetClusterReview(s,now)
	r.DiagnosticClusters=&clusters
	inputs,projections,valid:=makeFleetInvestigationInputs(s,now)
	outcomes,accountability,readiness,coordination,workload:=summarizeFleetInvestigationReports(inputs,projections,valid,now)
	r.Workload=&workload
	gaps,decisions:=makeFleetHypothesisMonitoringFromInputs(s,projections,valid,now)
	r.HypothesisGaps=&gaps
	r.GapDecisions=&decisions
	r.Coordination=&coordination
	r.Readiness=&readiness
	r.Accountability=&accountability
	r.MaintenanceOutcomes=&outcomes
	escalation:=restartknowledge.ReviewFleetEscalation(outcomes)
	r.MaintenanceEscalation=&escalation
	for _,name:=range []string{"performance","system","application"} {r.Coverage=append(r.Coverage,ManagementCoverage{Stream:name})}
	type aggregate struct {
		row FleetProactiveSource
		groups map[string]*FleetProactiveGroup
	}
	bySource:=map[string]*aggregate{}
	for _,source:=range []string{"native","synthetic"} {
		bySource[source]=&aggregate{row:FleetProactiveSource{SourceClass:source,Groups:[]FleetProactiveGroup{},Queue:[]FleetProactiveQueueRow{}},groups:map[string]*FleetProactiveGroup{}}
	}
	ids:=make([]string,0,len(s.Devices))
	for id:=range s.Devices {ids=append(ids,id)}
	sort.Strings(ids)
	for _,id:=range ids {
		d:=s.Devices[id]
		if d.Disabled {r.Disabled++;continue}
		r.Enabled++
		if d.ID!=id || !uuidRE.MatchString(id) {
			r.InvalidIdentity++;r.Unavailable++
			for i:=range r.Coverage {r.Coverage[i].Invalid++}
			continue
		}
		signals,coverage,capacity:=earlyWarningSignals(d,now)
		eligible:=map[string]bool{}
		for i:=0;i<3;i++ {
			q:=coverage[i].Status
			r.Coverage[i].add(q)
			if q=="native" || q=="synthetic" {eligible[q]=true}
		}
		if capacity!=nil && capacity.Warning {
			rule:="CAPACITY-PROJECTED"
			if capacity.Status=="threshold_reached" {rule="CAPACITY-REACHED"}
			signals=append(signals,EarlyWarningSignal{Rule:rule,SourceClass:coverage[0].Status,Recommendation:"Review OS volume growth, retention and verified capacity changes."})
		}
		rules:=map[string][]string{}
		history:=map[string]int{}
		for _,h:=range d.EarlyWarnings {
			source:=h.Opening.SourceClass
			if bySource[source]!=nil {history[source]++}
		}
		for _,v:=range signals {
			a:=bySource[v.SourceClass]
			if a==nil {continue}
			duplicate:=false
			for _,rule:=range rules[v.SourceClass] {if rule==v.Rule {duplicate=true}}
			if duplicate {continue}
			rules[v.SourceClass]=append(rules[v.SourceClass],v.Rule)
			g:=a.groups[v.Rule]
			if g==nil {
				g=&FleetProactiveGroup{Rule:v.Rule,SourceClass:v.SourceClass,DeviceSample:[]string{},Recommendation:v.Recommendation}
				a.groups[v.Rule]=g
			}
			g.Devices++
			if len(g.DeviceSample)<fleetProactiveSampleLimit {g.DeviceSample=append(g.DeviceSample,id)}
		}
		hasCurrent:=false
		for _,source:=range []string{"native","synthetic"} {
			a:=bySource[source]
			if eligible[source] {a.row.Eligible++}
			a.row.HistoryRecords+=history[source]
			current:=rules[source]
			if len(current)==0 {
				if history[source]>0 {a.row.HistoricalOnly++}
				continue
			}
			hasCurrent=true;a.row.Current++
			priority:="context_review"
			for _,rule:=range current {
				if rule=="CAPACITY-REACHED" {priority="capacity_threshold_review";break}
				if rule=="EW-APP" || rule=="EW-RESTART" {priority="recurrence_review"}
			}
			sort.Strings(current)
			a.row.Queue=append(a.row.Queue,FleetProactiveQueueRow{DeviceID:id,SourceClass:source,Priority:priority,Rules:current})
		}
		if hasCurrent {r.Current++} else if len(eligible)>0 {r.NoCurrent++} else {r.Unavailable++}
	}
	rank:=func(v string)int {switch v {case "capacity_threshold_review":return 0;case "recurrence_review":return 1;default:return 2}}
	for _,source:=range []string{"native","synthetic"} {
		a:=bySource[source]
		for _,g:=range a.groups {a.row.Groups=append(a.row.Groups,*g)}
		sort.Slice(a.row.Groups,func(i,j int)bool {
			x,y:=a.row.Groups[i],a.row.Groups[j]
			if x.Devices!=y.Devices {return x.Devices>y.Devices};return x.Rule<y.Rule
		})
		sort.Slice(a.row.Queue,func(i,j int)bool {
			x,y:=a.row.Queue[i],a.row.Queue[j]
			if rank(x.Priority)!=rank(y.Priority) {return rank(x.Priority)<rank(y.Priority)}
			if len(x.Rules)!=len(y.Rules) {return len(x.Rules)>len(y.Rules)}
			return x.DeviceID<y.DeviceID
		})
		if len(a.row.Queue)>fleetProactiveQueueLimit {
			a.row.Omitted=len(a.row.Queue)-fleetProactiveQueueLimit
			a.row.Queue=a.row.Queue[:fleetProactiveQueueLimit]
		}
		r.Sources=append(r.Sources,a.row)
	}
	return r
}

func (a *app) readFleetProactive(w http.ResponseWriter,r *http.Request)(FleetProactiveReport,bool) {
	if !a.admin(w,r) {return FleetProactiveReport{},false}
	a.s.mu.Lock()
	out:=makeFleetProactive(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}
func (a *app) getFleetProactive(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readFleetProactive(w,r);ok {jsonOut(w,200,out)}
}

var fleetProactiveTemplate=template.Must(template.New("fleet-proactive").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Fleet proactive review</title><style>body{font:16px system-ui;max-width:1150px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%;margin:1rem 0}td,th{text-align:left;padding:.5rem;border-bottom:1px solid #ddd;overflow-wrap:anywhere}th{background:#e8edf4}p{line-height:1.5}.scroll{overflow:auto}section{border-top:1px solid #ddd;margin-top:2rem}</style><nav><a href="/lab/management-report">Operational summary</a> · <a href="/lab/maintenance-report">Preventive maintenance</a> · <a href="/lab/fleet-proactive">JSON</a> · <a href="/lab/fleet-incidents">Exact signature incident records</a></nav><h1>Fleet proactive review</h1><p>{{.AsOf}} · {{.Status}}</p><p>{{.Limitation}}</p>{{if eq .Status "scan_limit_exceeded"}}<p>Registered {{.Registered}}. Scan skipped; current counts unavailable.</p>{{else}}<p>Registered {{.Registered}} · Enabled {{.Enabled}} · Disabled {{.Disabled}}</p><p>Distinct devices with current signals {{.Current}} · Eligible without current signals {{.NoCurrent}} · No eligible warning stream {{.Unavailable}} · Invalid identity {{.InvalidIdentity}}</p><h2>Enabled-device coverage</h2><div class="scroll"><table><tr><th>Stream</th><th>Native</th><th>Synthetic</th><th>Missing</th><th>Stale</th><th>Invalid</th><th>Incomplete</th></tr>{{range .Coverage}}<tr><td>{{.Stream}}</td><td>{{.Native}}</td><td>{{.Synthetic}}</td><td>{{.Missing}}</td><td>{{.Stale}}</td><td>{{.Invalid}}</td><td>{{.Incomplete}}</td></tr>{{end}}</table></div><section>{{with .DiagnosticClusters}}<h2>Fleet diagnostic clusters</h2><p>{{.Status}} · Registered {{.Registered}}{{if ne .Status "scan_limit_exceeded"}} · Excluded {{.Excluded}}{{end}}</p><p>{{.Limitation}}</p>{{range .Sources}}{{$source := .Source}}<h3>{{.Source}} · Numeric stop-code clusters</h3><p>Eligible {{.Eligible}} · With reported codes {{.WithCodes}} · Clusters {{.Total}} · Displayed {{len .Clusters}}</p><div class="scroll"><table><tr><th>Numeric code (decimal)</th><th>Distinct devices</th><th>Configuration coverage and patterns</th><th>Reviewed maintenance context</th></tr>{{range .Clusters}}<tr><td><a href="/lab/fleet-cluster-report/{{$source}}/{{.Code}}">{{.Code}}</a></td><td>{{.Devices}}</td><td>Inventory {{.InventoryEligible}} · Software {{.SoftwareEligible}} · Driver coverage {{.DriverEligible}}<p>Repeated profiles {{.ProfileTotal}} · Displayed {{len .Profiles}}</p>{{range .Profiles}}<p>{{.CPUs}} visible CPUs · {{.RAM}} RAM bytes · {{.Volume}} caller-visible volume bytes · Devices {{.Devices}}</p>{{end}}<p>Shared registration tuples {{.SharedRegistrations}} · Largest shared tuple device count {{.MaxRegistrationDevices}}</p></td><td>Reviewed finding {{.ReviewedFinding}} · Persistent {{.PersistentFinding}} · Reported gap {{.GapFinding}} · History unavailable {{.HistoryUnavailable}}</td></tr>{{else}}<tr><td colspan="4">No eligible repeated code cluster observed.</td></tr>{{end}}</table></div>{{with .Investigation}}<h4>Prioritized cluster investigation</h4><p>{{.Status}} · Displayed cluster candidates {{.Candidates}} · Clusters outside candidate set {{.ClusterOmitted}} · Candidate rows omitted {{.QueueOmitted}}</p><p>{{.Limitation}}</p><ol>{{range .Items}}<li><strong><a href="/lab/fleet-cluster-report/{{$source}}/{{.Code}}">Numeric stop code (decimal) {{.Code}}</a></strong> · Distinct devices {{.Devices}} · Persistent reviewed findings {{.Persistent}} · Reported gaps {{.ReportedGaps}}<p>Unavailable: inventory {{.MissingInventory}}, software {{.MissingSoftware}}, driver {{.MissingDrivers}}, history {{.MissingHistory}}.</p><ul>{{range .Checks}}<li>{{.}}</li>{{end}}</ul></li>{{else}}<li>No supported cluster review item.</li>{{end}}</ol>{{end}}{{else}}<p>Cluster source counts unavailable.</p>{{end}}{{end}}</section><section>{{with .MaintenanceOutcomes}}<h2>Fleet maintenance outcomes</h2><p>{{.Status}} · Distinct requested endpoints {{.DistinctDevices}}</p><p>{{.Limitation}}</p><h3>Source summaries</h3><div class="scroll"><table><tr><th>Source</th><th>Distinct endpoints</th><th>Cluster-endpoint requests</th><th>No post-request action</th><th>Unavailable task / invalid action</th><th>Live rule: persistent / pending / no signal unverified / unavailable</th><th>Retained rule: persistent / pending / no signal unverified / unavailable</th><th>Numeric signature: later code / no code unverified / gap / not applicable</th></tr>{{range .Sources}}<tr><td>{{.Source}}</td><td>{{.DistinctDevices}}</td><td>{{.Requests}}</td><td>{{.NoAction}}</td><td>{{.TaskUnavailable}} / {{.InvalidAction}}</td><td>{{.LivePersistent}} / {{.LivePending}} / {{.LiveQuiet}} / {{.LiveUnavailable}}</td><td>{{.RetainedPersistent}} / {{.RetainedPending}} / {{.RetainedQuiet}} / {{.RetainedUnavailable}}</td><td>{{.LaterCode}} / {{.NoCodeUnverified}} / {{.SignatureGap}} / {{.SignatureNotApplicable}}</td></tr>{{else}}<tr><td colspan="8">No valid source summary.</td></tr>{{end}}</table></div><h3>Workspace outcomes</h3><div class="scroll"><table><tr><th>Workspace (decimal code)</th><th>Cluster-endpoint requests</th><th>No post-request action</th><th>Unavailable task / invalid action</th><th>Live rule: persistent / pending / no signal unverified / unavailable</th><th>Retained rule: persistent / pending / no signal unverified / unavailable</th><th>Numeric signature: later code / no code unverified / gap / not applicable</th></tr>{{range .Workspaces}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Requests}}</td><td>{{.NoAction}}</td><td>{{.TaskUnavailable}} / {{.InvalidAction}}</td><td>{{.LivePersistent}} / {{.LivePending}} / {{.LiveQuiet}} / {{.LiveUnavailable}}</td><td>{{.RetainedPersistent}} / {{.RetainedPending}} / {{.RetainedQuiet}} / {{.RetainedUnavailable}}</td><td>{{.LaterCode}} / {{.NoCodeUnverified}} / {{.SignatureGap}} / {{.SignatureNotApplicable}}</td></tr>{{else}}<tr><td colspan="7">No valid workspace outcomes.</td></tr>{{end}}</table></div>{{end}}</section><section>{{with .MaintenanceEscalation}}<h2>Fleet maintenance escalation review</h2><p>{{.Status}}</p><p>{{.Limitation}}</p>{{range .Sources}}{{$source := .Source}}<h3>{{.Source}}</h3><p>Candidate workspaces {{.Total}} · Omitted {{.Omitted}}</p><ol>{{range .Items}}<li><a href="/lab/fleet-workspace-report/{{$source}}/{{.Code}}">Workspace {{.Code}}</a> · {{.Priority}} · Cluster-endpoint requests {{.Requests}}<ul>{{range .Reasons}}<li>{{.Kind}} · {{.Count}}: {{.Check}}</li>{{end}}</ul></li>{{else}}<li>No supported review item.</li>{{end}}</ol>{{else}}<p>Escalation summary unavailable.</p>{{end}}{{end}}</section><section>{{with .Accountability}}<h2>Fleet accountability monitoring</h2><p>{{.Status}}</p><p>{{.Limitation}}</p>{{range .Sources}}<h3>{{.Source}} · Review accountability</h3><p>Cluster-endpoint requests {{.Requests}} · Acknowledged {{.Acknowledged}} · Unacknowledged {{.Unacknowledged}} · Changed review {{.Changed}} · Outside actionable queue {{.OutsideQueue}}</p><p>Pending review at least 24 hours {{.Pending24h}} · At least seven days {{.Pending7d}} · Oldest pending request (whole hours) {{.OldestPendingHours}}</p><h4>Reported owner workload</h4><p>Reported labels {{.OwnerTotal}} · Omitted {{.OwnerOmitted}}</p><table><tr><th>Reported owner</th><th>Acknowledged cluster-endpoint requests</th></tr>{{range .Owners}}<tr><td>{{.Owner}}</td><td>{{.Requests}}</td></tr>{{else}}<tr><td colspan="2">No current matching acknowledgement.</td></tr>{{end}}</table>{{end}}<h3>Workspace accountability</h3><div class="scroll"><table><tr><th>Workspace</th><th>Requests</th><th>Acknowledged</th><th>Unacknowledged</th><th>Changed</th><th>Outside queue</th><th>Pending ≥24h / ≥7d</th><th>Oldest pending hours</th></tr>{{range .Workspaces}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Requests}}</td><td>{{.Acknowledged}}</td><td>{{.Unacknowledged}}</td><td>{{.Changed}}</td><td>{{.OutsideQueue}}</td><td>{{.Pending24h}} / {{.Pending7d}}</td><td>{{.OldestPendingHours}}</td></tr>{{else}}<tr><td colspan="8">No valid workspace accountability summary.</td></tr>{{end}}</table></div>{{end}}</section><section>{{with .Readiness}}<h2>Fleet investigation readiness</h2><p>{{.Status}} · Distinct endpoints with pending requirements {{.DistinctPendingDevices}}</p><p>{{.Limitation}}</p><h3>Source summaries</h3><div class="scroll"><table><tr><th>Source</th><th>Distinct pending endpoints</th><th>Requirements / Supported / Pending</th><th>Not requested / Awaiting snapshot</th><th>Association / Marker gaps</th><th>Manual / Endpoint / Validation unavailable</th><th>Reported gaps (independent)</th></tr>{{range .Sources}}<tr><td>{{.Source}}</td><td>{{.DistinctPendingDevices}}</td><td>{{.Total}} / {{.Supported}} / {{.Pending}}</td><td>{{.NotRequested}} / {{.AwaitingSnapshot}}</td><td>{{.AssociationGap}} / {{.MarkerUnavailable}}</td><td>{{.ManualReview}} / {{.EndpointUnavailable}} / {{.ValidationUnavailable}}</td><td>{{.ReportedGap}}</td></tr>{{else}}<tr><td colspan="7">No valid readiness summary.</td></tr>{{end}}</table></div><h3>Workspace evidence requirements</h3><div class="scroll"><table><tr><th>Workspace</th><th>Requirements / Supported / Pending</th><th>Not requested / Awaiting snapshot</th><th>Association / Marker gaps</th><th>Manual / Endpoint / Validation unavailable</th><th>Reported gaps (independent)</th></tr>{{range .Workspaces}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Total}} / {{.Supported}} / {{.Pending}}</td><td>{{.NotRequested}} / {{.AwaitingSnapshot}}</td><td>{{.AssociationGap}} / {{.MarkerUnavailable}}</td><td>{{.ManualReview}} / {{.EndpointUnavailable}} / {{.ValidationUnavailable}}</td><td>{{.ReportedGap}}</td></tr>{{else}}<tr><td colspan="6">No valid workspace readiness summary.</td></tr>{{end}}</table></div>{{end}}</section><section>{{with .Coordination}}<h2>Fleet investigation coordination</h2><p>{{.Status}} · Pending actions {{.Pending}} · Review first {{.Ready}} · Deferred {{.Deferred}} · Shared review groups {{.SharedGroups}} · Actions in shared groups {{.SharedActions}} · Omitted groups {{.Omitted}}</p><p>{{.Limitation}}</p><div class="scroll"><table><tr><th>Source / Endpoint</th><th>Shared review action</th><th>Independent workspace requests</th></tr>{{range .Groups}}<tr><td>{{.Source}} · {{.Device}}</td><td>{{.Action}}</td><td>{{$source:=.Source}}{{range .References}}<p><a href="/lab/fleet-workspace-report/{{$source}}/{{.Code}}">Code {{.Code}}</a> · Request {{.RequestRevision}}{{if .CollectionID}} · Collection {{.CollectionID}}{{end}}</p>{{end}}</td></tr>{{else}}<tr><td colspan="3">No shared review group available.</td></tr>{{end}}</table></div>{{end}}</section><section>{{with .Workload}}<h2>Fleet investigation workload</h2><p>{{.Status}} · Pending actions {{.Pending}} · Review first {{.Ready}} · Deferred {{.Deferred}} · Shared review groups {{.SharedGroups}} · Actions in shared groups {{.SharedActions}}</p><p>{{.Limitation}}</p>{{range .Sources}}<h3>{{.Source}} · Reported owner workload</h3><p>Pending {{.Pending}} · Review first {{.Ready}} · Deferred {{.Deferred}}</p><table><tr><th>Acknowledgement context</th><th>Pending</th><th>Review first</th><th>Deferred</th></tr><tr><td>Current reported owner</td><td>{{.CurrentOwner.Pending}}</td><td>{{.CurrentOwner.Ready}}</td><td>{{.CurrentOwner.Deferred}}</td></tr><tr><td>Changed acknowledgement</td><td>{{.ChangedOwner.Pending}}</td><td>{{.ChangedOwner.Ready}}</td><td>{{.ChangedOwner.Deferred}}</td></tr><tr><td>No acknowledgement</td><td>{{.NoOwner.Pending}}</td><td>{{.NoOwner.Ready}}</td><td>{{.NoOwner.Deferred}}</td></tr></table><p>Reported labels {{.OwnerTotal}} · Omitted {{.OwnerOmitted}} · Actions for omitted labels {{.OmittedOwnerActions.Pending}}</p><table><tr><th>Reported owner</th><th>Pending</th><th>Review first</th><th>Deferred</th></tr>{{range .Owners}}<tr><td>{{.Owner}}</td><td>{{.Pending}}</td><td>{{.Ready}}</td><td>{{.Deferred}}</td></tr>{{else}}<tr><td colspan="4">No current matching reported owner for pending actions.</td></tr>{{end}}</table>{{end}}{{end}}</section><section>{{with .HypothesisGaps}}<h2>Fleet hypothesis evidence gaps</h2><p>{{.Status}} · Current endpoint requests {{.Requests}} · Distinct devices {{.DistinctDevices}} · Confirmation checks {{.Checks}} · Linked collections {{.Collections}} · Omitted hypotheses {{.Omitted}}</p><p>{{.Limitation}}</p><div class="scroll"><table><tr><th>Source</th><th>Requests / Distinct devices</th><th>Context unavailable / Invalid / Code not observed</th><th>Additional confirmation required</th><th>Checks: missing requirement / Not requested / Tracked pending</th><th>Receipt mismatch / Bounded context / Manual</th><th>Linked collections / Omitted hypotheses</th></tr>{{range .Sources}}<tr><td>{{.Source}}</td><td>{{.Requests}} / {{.DistinctDevices}}</td><td>{{.Unavailable}} / {{.Invalid}} / {{.Absent}}</td><td>{{.Review}}</td><td>{{.Missing}} / {{.Unrequested}} / {{.TrackedPending}}</td><td>{{.Mismatch}} / {{.Bounded}} / {{.Manual}}</td><td>{{.Collections}} / {{.Omitted}}</td></tr>{{end}}</table></div><h3>Workspace evidence review priorities</h3><p>Ordered by source, then unavailable or invalid context counts and confirmation check volume; not failure severity.</p><div class="scroll"><table><tr><th>Workspace</th><th>Requests</th><th>Unavailable / Invalid / Code not observed</th><th>Checks</th><th>Missing / Not requested / Tracked pending</th><th>Receipt mismatch / Bounded / Manual</th><th>Linked collections / Omitted</th></tr>{{range .Workspaces}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Requests}}</td><td>{{.Unavailable}} / {{.Invalid}} / {{.Absent}}</td><td>{{.Checks}}</td><td>{{.Missing}} / {{.Unrequested}} / {{.TrackedPending}}</td><td>{{.Mismatch}} / {{.Bounded}} / {{.Manual}}</td><td>{{.Collections}} / {{.Omitted}}</td></tr>{{else}}<tr><td colspan="7">No retained workspace evidence gap summary.</td></tr>{{end}}</table></div>{{with .Queue}}<h3>Targeted hypothesis evidence review queue</h3><p>Review opportunities {{.Total}} · Omitted {{.Omitted}} · Referenced checks {{.Checks}} · Context reviews {{.ContextReviews}}</p><p>{{.Limitation}}</p><div class="scroll"><table><tr><th>Workspace</th><th>Endpoint / Request</th><th>Review kind / Status</th><th>Collection</th><th>Referenced checks / Action revisions</th></tr>{{range .Items}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}} · {{.Status}}</td><td>{{.CollectionKind}}{{if .CollectionID}} · {{.CollectionID}}{{end}}</td><td>{{.Checks}} · {{.CheckKinds}}{{if .ActionRevisions}} · {{.ActionRevisions}}{{end}}</td></tr>{{else}}<tr><td colspan="5">No targeted review opportunities.</td></tr>{{end}}</table></div>{{end}}{{end}}</section>{{with .GapDecisions}}<section><h2>Fleet evidence gap decision monitoring</h2><p>{{.Status}} · Review opportunities {{.Total}} · Decisions pending {{.Pending}} · Deferred {{.Deferred}} · Noncurrent {{.Noncurrent}} · History events {{.History}} · Workspace omissions {{.Omitted}}</p><p>{{.Limitation}}</p><h3>Advisory review re-escalation</h3><p>Due {{.Aging.Due}} · Pending request age {{.Aging.PendingDue}} · Changed context {{.Aging.ChangedContext}} · Follow-up {{.Aging.FollowupDue}} · Manual {{.Aging.ManualDue}} · Deferred {{.Aging.DeferredDue}} · Reviewed gap recheck {{.Aging.ReviewedDue}}</p><p>24h pending/follow-up/manual, 72h deferred, 168h reviewed gap; changed context immediately. Request age is not gap age. These are advisory intervals, not SLA breaches or failure severity.</p><div class="scroll"><table><tr><th>Source</th><th>Total / Pending</th><th>Reviewed / Follow-up / Manual / Deferred</th><th>Noncurrent / History</th><th>Omitted</th><th>Reviews due / Changed context</th></tr>{{range .Sources}}<tr><td>{{.Source}}</td><td>{{.Total}} / {{.Pending}}</td><td>{{.Reviewed}} / {{.Followup}} / {{.Manual}} / {{.Deferred}}</td><td>{{.Noncurrent}} / {{.History}}</td><td>{{.Omitted}}</td><td>{{.Aging.Due}} / {{.Aging.ChangedContext}}</td></tr>{{end}}</table></div><div class="scroll"><table><tr><th>Workspace</th><th>Total / Pending</th><th>Reviewed / Follow-up / Manual / Deferred</th><th>Noncurrent / History</th><th>Omitted</th><th>Reviews due / Changed context</th></tr>{{range .Workspaces}}<tr><td><a href="/lab/fleet-workspace-report/{{.Source}}/{{.Code}}">{{.Source}} · {{.Code}}</a></td><td>{{.Total}} / {{.Pending}}</td><td>{{.Reviewed}} / {{.Followup}} / {{.Manual}} / {{.Deferred}}</td><td>{{.Noncurrent}} / {{.History}}</td><td>{{.Omitted}}</td><td>{{.Aging.Due}} / {{.Aging.ChangedContext}}</td></tr>{{else}}<tr><td colspan="6">No valid workspace decision summary.</td></tr>{{end}}</table></div></section>{{end}}{{range .Sources}}<section><h2>{{.SourceClass}}</h2><p>Eligible {{.Eligible}} · Current {{.Current}} · Historical records {{.HistoryRecords}} · History without current signal {{.HistoricalOnly}}</p><h3>Common warning categories (not common causes)</h3><div class="scroll"><table><tr><th>Rule</th><th>Distinct devices</th><th>Review action</th></tr>{{range .Groups}}<tr><td>{{.Rule}}</td><td>{{.Devices}}</td><td>{{.Recommendation}}</td></tr>{{else}}<tr><td colspan="3">No current signals; not proof of health.</td></tr>{{end}}</table></div><h3>Prioritized endpoint review</h3><p>Omitted queue rows: {{.Omitted}}</p><div class="scroll"><table><tr><th>Endpoint</th><th>Priority</th><th>Rules</th></tr>{{range .Queue}}<tr><td><a href="/lab/early-warnings-report/{{.DeviceID}}">{{.DeviceID}}</a></td><td>{{.Priority}}</td><td>{{.Rules}}</td></tr>{{else}}<tr><td colspan="3">No current review rows.</td></tr>{{end}}</table></div></section>{{end}}{{end}}</html>`))
func (a *app) fleetProactivePage(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readFleetProactive(w,r);ok {w.Header().Set("Content-Type","text/html; charset=utf-8");_ = fleetProactiveTemplate.Execute(w,out)}
}
