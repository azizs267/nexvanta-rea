package main

import (
	"html/template"
	"net/http"
	"time"
	"eop.local/s1lab/internal/restartknowledge"
)

type UnifiedDiagnosticFinding struct {
	Code string `json:"code"`
	SourceClass string `json:"source_class"`
	Evidence string `json:"evidence"`
	At *time.Time `json:"at,omitempty"`
	SystemRecords []uint64 `json:"system_record_ids,omitempty"`
	ApplicationRecords []uint64 `json:"application_record_ids,omitempty"`
	EarlierApplicationRecords []uint64 `json:"earlier_application_record_ids,omitempty"`
	CPU int `json:"cpu_bp,omitempty"`
	RAM int `json:"ram_bp,omitempty"`
	Disk int `json:"os_volume_used_bp,omitempty"`
	NextCheck string `json:"next_check"`
}

type UnifiedDiagnosticCoverage struct {
	Stream string `json:"stream"`
	Status string `json:"status"`
}

type UnifiedDiagnosticReport struct {
	ContextHypotheses *restartknowledge.ContextHypotheses `json:"context_hypotheses,omitempty"`
	InvestigationPlan *UnifiedInvestigationPlan `json:"investigation_plan,omitempty"`
	TemporalEvidence *UnifiedTemporalReport `json:"temporal_evidence,omitempty"`
	RestartInvestigation *RestartInvestigationReport `json:"restart_investigation,omitempty"`
	Hypotheses []UnifiedDiagnosticHypothesis `json:"hypotheses"`
	AsOf time.Time `json:"as_of"`
	DeviceID string `json:"device_id"`
	Status string `json:"status"`
	RootCause string `json:"root_cause"`
	Coverage []UnifiedDiagnosticCoverage `json:"coverage"`
	Findings []UnifiedDiagnosticFinding `json:"findings"`
	Limitation string `json:"limitation"`
}

func makeUnifiedDiagnostics(d Device,now time.Time) UnifiedDiagnosticReport {
	r:=UnifiedDiagnosticReport{AsOf:now,DeviceID:d.ID,Status:"evidence_unavailable",RootCause:"unknown",Hypotheses:[]UnifiedDiagnosticHypothesis{},Coverage:[]UnifiedDiagnosticCoverage{},Findings:[]UnifiedDiagnosticFinding{},Limitation:"Deterministic diagnostic review, not a verified cause or health score. Source labels are client assertions. Boot observation is not failure onset. Resource readings and changes are context, not proof of causation. Bounded snapshots, not continuous monitoring. Missing or incomplete evidence does not establish health. No automatic remediation."}
	if d.Disabled { r.Status="device_disabled";return r }
	q:=managementDeviceCoverage(d,now)
	eligible:=func(i int)bool { return q[i]=="native" || q[i]=="synthetic" }
	for i,name:=range []string{"performance","system","application","inventory","drivers","software"} {
		r.Coverage=append(r.Coverage,UnifiedDiagnosticCoverage{name,q[i]})
		if eligible(i) { r.Status="eligible_evidence_no_findings" }
	}
	add:=func(f UnifiedDiagnosticFinding) { r.Findings=append(r.Findings,f);r.Status="review_findings" }
	var sys *StoredReliability
	var app *StoredApplication
	if eligible(1) {
		sys=d.Reliability
		v:=makeReport(d.ID,sys,now)
		if v.Correlation!=nil && v.Correlation.Status=="candidate_associations" && v.Correlation.RepeatedPattern && len(v.Correlation.Unassigned)==0 {
			ids:=[]uint64{}
			for _,b:=range v.Correlation.Candidates {
				if b.At.Before(v.CollectedAt.Add(-24*time.Hour)) || b.At.After(v.CollectedAt) { continue }
				if b.Classification=="unclean_associated" || b.Classification=="bugcheck_associated" { ids=append(ids,b.BootRecords...) }
			}
			add(UnifiedDiagnosticFinding{Code:"repeated_unexpected_boot_candidates",SourceClass:q[1],Evidence:"Repeated unexpected boot candidates in retained system records; failure onset and cause unknown.",SystemRecords:ids,NextCheck:"Review distinct boot sessions, bugcheck/dump metadata and power or thermal evidence."})
		} else if v.Event41Count>=2 {
			add(UnifiedDiagnosticFinding{Code:"repeated_unclean_markers_unresolved",SourceClass:q[1],Evidence:"Multiple Event 41 markers; distinct unexpected boots are not established.",NextCheck:"Review system record IDs and boot session boundaries in the reliability report."})
		}
		if v.Event41Count>0 || v.State=="restart_or_crash_markers_observed" {
			ids:=[]uint64{}
			for _,e:=range v.Evidence { k:=eventKind(e.Provider,e.EventID);if k=="unclean_marker" || k=="unclean_shutdown_marker" { ids=append(ids,e.RecordID) } }
			if len(ids)>0 { add(UnifiedDiagnosticFinding{Code:"unclean_restart_markers",SourceClass:q[1],SystemRecords:ids,Evidence:"Unclean shutdown or restart markers are present; power loss and crash cannot be distinguished from these markers alone.",NextCheck:"Review independent power and boot evidence."}) }
		}
		if v.BugcheckMarkers>0 { ids:=[]uint64{};for _,e:=range v.Evidence { k:=eventKind(e.Provider,e.EventID);if k=="bugcheck_marker" || (k=="unclean_marker" && e.Bugcheck!=nil && *e.Bugcheck!=0) { ids=append(ids,e.RecordID) } };add(UnifiedDiagnosticFinding{Code:"bugcheck_markers",SourceClass:q[1],SystemRecords:ids,Evidence:"Bugcheck markers are present; driver, hardware and software cause are not established.",NextCheck:"Collect authorized dump metadata and compare failure signatures."}) }
	}
	if eligible(2) {
		app=d.Application
		v:=makeApplicationReport(d.ID,app,now)
		for _,g:=range v.Groups {
			if g.Repeated { add(UnifiedDiagnosticFinding{Code:"repeated_application_signature",SourceClass:q[2],Evidence:"Repeated application fault record signature; records may not be independent crashes.",ApplicationRecords:g.RecordIDs,NextCheck:"Verify application and module versions; review authorized crash evidence."}) }
		}
	}
	if eligible(0) {
		p:=d.Performance
		var correlated *StoredReliability
		if sys!=nil && q[0]==q[1] { correlated=sys }
		v:=makePerformanceReport(d.ID,p,correlated,now)
		for _,b:=range v.PreBoot {
			for _,sample:=range b.Samples {
				if sample.CPU<9000 && sample.RAM<9000 && sample.Disk<9000 { continue }
				t:=sample.At
				add(UnifiedDiagnosticFinding{Code:"resource_pressure_before_boot_observation",SourceClass:q[0],Evidence:"At least one reported resource reading reached 90%; sampled before boot observation, not necessarily before failure. Disk is volume occupancy, not I/O latency.",At:&t,SystemRecords:b.BootRecords,CPU:sample.CPU,RAM:sample.RAM,Disk:sample.Disk,NextCheck:"Compare resource trends and independent failure evidence; do not infer a reboot cause from utilization."})
				break
			}
		}
		last:=p.Snapshot.Samples[len(p.Snapshot.Samples)-1]
		if last.CPU>=9000 || last.RAM>=9000 || last.Disk>=9000 {
			t:=last.At
			add(UnifiedDiagnosticFinding{Code:"current_resource_pressure",SourceClass:q[0],Evidence:"Latest eligible sample reached the provisional 90% review threshold for CPU, RAM or volume occupancy; not a sustained trend.",At:&t,CPU:last.CPU,RAM:last.RAM,Disk:last.Disk,NextCheck:"Collect additional samples and review authorized workload and capacity evidence."})
		}
	}
	if sys!=nil {
		if q[1]!=q[2] { app=nil }
		c:=makeChangeReport(d.ID,sys,app,now)
		for _,l:=range c.Links {
			t:=l.At
			f:=UnifiedDiagnosticFinding{Code:"prior_update_marker_association",SourceClass:q[1],Evidence:"A prior update marker falls in the existing temporal review window; update identity and causal relationship are unverified.",At:&t,SystemRecords:append([]uint64{},l.PriorUpdateRecords...),NextCheck:"Verify update identity, compare earlier failure signatures and unaffected endpoints."}
			if l.Channel=="System" { f.SystemRecords=append(f.SystemRecords,l.Records...) } else { f.ApplicationRecords=l.Records }
			if len(l.EarlierMatchingAppRecords)>0 { f.EarlierApplicationRecords=append([]uint64{},l.EarlierMatchingAppRecords...);f.Evidence+=" Matching application records also predate the update marker." }
			add(f)
		}
	}
	if eligible(4) {
		v:=makeDriverReport(d,now)
		if v.ChangeStatus=="tuple_difference_observed" { t:=d.Drivers.Snapshot.CollectedAt;add(UnifiedDiagnosticFinding{Code:"driver_registration_difference",SourceClass:q[4],At:&t,Evidence:"Driver tuple differences observed between retained snapshots; change time and causal relationship unknown.",NextCheck:"Verify driver identity and installation history before comparing to failure records."}) }
	}
	if eligible(5) {
		v:=makeSoftwareReport(d,now)
		if v.ChangeStatus=="tuple_difference_observed" { t:=d.Software.Snapshot.CollectedAt;add(UnifiedDiagnosticFinding{Code:"software_registration_difference",SourceClass:q[5],At:&t,Evidence:"Software registration differences observed between retained snapshots; not proof of installation or cause.",NextCheck:"Review actual approved software change history and relevant application evidence."}) }
	}
	r.RestartInvestigation=makeRestartInvestigation(d,r,now)
	if r.RestartInvestigation!=nil {r.RestartInvestigation.MaintenanceContext=makeRestartMaintenanceContext(d,r.RestartInvestigation,now)}
	r.TemporalEvidence=makeTemporalEvidence(d,r.RestartInvestigation,q)
	r.InvestigationPlan=makeInvestigationPlan(r.RestartInvestigation,r.TemporalEvidence)
	hypotheses:=diagnosticHypothesesFromReport(r)
	r.Hypotheses=hypotheses.Hypotheses
	r.ContextHypotheses=hypotheses.ContextHypotheses
	return r
}

func (a *app) readUnifiedDiagnostics(w http.ResponseWriter,r *http.Request)(UnifiedDiagnosticReport,bool) {
	if !a.admin(w,r) { return UnifiedDiagnosticReport{},false }
	a.s.mu.Lock()
	id:=r.PathValue("id")
	d,ok:=a.s.s.Devices[id]
	if !ok || d.ID!=id { a.s.mu.Unlock();fail(w,404,"device not found");return UnifiedDiagnosticReport{},false }
	out:=makeUnifiedDiagnostics(d,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}

func (a *app) getUnifiedDiagnostics(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readUnifiedDiagnostics(w,r);ok { jsonOut(w,200,out) }
}

var unifiedDiagnosticTemplate=template.Must(template.New("unified-diagnostics").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Unified endpoint diagnostics</title><style>body{font:16px system-ui;max-width:1100px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:.5rem;border-bottom:1px solid #ddd}th{background:#e8edf4}p{line-height:1.5}article{border-top:1px solid #ddd;padding:.5rem 0}</style><a href="/">Endpoints</a> · <a href="/lab/unified-diagnostics/{{.DeviceID}}">JSON</a> · <a href="/lab/diagnostic-hypotheses/{{.DeviceID}}">Hypotheses JSON</a> · <a href="/lab/endpoint-knowledge-report/{{.DeviceID}}">Diagnostic knowledge</a> · <a href="/lab/early-warnings-report/{{.DeviceID}}">Early warnings</a> · <a href="/lab/reports/{{.DeviceID}}">Reliability</a> · <a href="/lab/application-report/{{.DeviceID}}">Application</a> · <a href="/lab/performance-report/{{.DeviceID}}">Performance</a> · <a href="/lab/change-report/{{.DeviceID}}">Change</a><h1>Unified endpoint diagnostics</h1><p>{{.DeviceID}} · {{.AsOf}} · {{.Status}}</p><p>Root cause: {{.RootCause}}. {{.Limitation}}</p><h2>Evidence coverage</h2><table><tr><th>Stream</th><th>Status</th></tr>{{range .Coverage}}<tr><td>{{.Stream}}</td><td>{{.Status}}</td></tr>{{end}}</table>{{with .RestartInvestigation}}<h2>Restart investigation dossier</h2><p>{{.Status}} · {{.SourceClass}} · Root cause: {{.RootCause}}</p><p>{{.Limitation}}</p><p>Unexpected boot candidates in 24h: {{.Unexpected24h}} · Unassigned markers: {{.UnassignedRecords}}</p>{{range .Boots}}<article><h3>{{.At}} — {{.Classification}}</h3><p>Boot records {{.BootRecords}} · Unclean records {{.UncleanRecords}} · Bugcheck records {{.BugcheckRecords}} · Initiated records {{.InitiatedRecords}}</p>{{if .BugcheckCodes}}<p>Reported nonzero bugcheck codes: {{.BugcheckCodes}}</p>{{end}}<p>{{.FailureMode}}</p><p>Signature evidence: {{.SignatureStatus}}</p>{{range .Signatures}}<h4>{{.Hex}} — {{.Name}}</h4><p>{{.Meaning}} · {{.Area}} · Records {{.RecordIDs}}</p><p>{{.NextCheck}}</p>{{if .Reference}}<p><a href="{{.Reference}}" rel="noreferrer">Microsoft bugcheck reference</a></p>{{end}}{{end}}{{with .UpdateContext}}<p>Prior update marker: {{.At}} · Records {{.RecordIDs}} · Gap {{.GapSeconds}} seconds. {{.Interpretation}}</p>{{end}}{{range .Context}}<p>Context: {{.Code}} · {{.Evidence}} · System record IDs {{.SystemRecords}}</p>{{end}}<p>Missing evidence:</p><ul>{{range .MissingEvidence}}<li>{{.}}</li>{{end}}</ul><p>Next check: {{.NextCheck}}</p></article>{{else}}<p>No eligible boot candidate dossier; not proof of health.</p>{{end}}{{with .MaintenanceContext}}<h3>Historical restart maintenance context</h3><p>{{.Status}} · {{.SourceClass}} {{.TaskID}}</p><p>{{.Limitation}}</p>{{range .Attempts}}<p>Action revision {{.ActionRevision}} · {{.ActionAt}} · {{.Disposition}} · Reviewed {{.ReviewedAt}} · {{.Outcome}} (unverified) · Later unexpected boot records {{.LaterBootRecords}}</p>{{with .Finding}}<p>Operator-reported finding: {{.Kind}} · {{.Source}} {{.Stream}}{{with .CollectedAt}} · Snapshot {{.}}{{end}}{{with .SampleAt}} · Sample {{.}}{{end}}{{if .Records}} · Snapshot record sample {{.Records}}{{end}}. Unverified assertion; references are server-captured context, not proof of inspection.</p>{{end}}<p>Signature comparison: {{.SignatureComparison}}</p>{{with .Baseline}}<p>Action-time baseline collected {{.CollectedAt}} · {{.SourceClass}}</p>{{range .Signatures}}<p>Baseline code {{.Code}} · Boot record {{.BootRecord}} · Evidence {{.EvidenceRecords}}</p>{{end}}{{end}}{{range .LaterSameCode}}<p>Later same numeric code {{.Code}} · Boot record {{.BootRecord}} · Evidence {{.EvidenceRecords}}</p>{{end}}{{else}}<p>No eligible reviewed attempt in supplied history.</p>{{end}}{{with .Feedback}}<h3>Reviewed maintenance feedback</h3><p>{{.Status}} · Reviewed attempts {{.Reviewed}} · Follow-up checks {{.Total}}{{if .Truncated}} (display limited){{end}}</p><table><tr><th>Reported disposition</th><th>Reviewed</th><th>Persistent</th><th>No signal (unverified)</th><th>Inconclusive</th></tr>{{range .Dispositions}}<tr><td>{{.Disposition}}</td><td>{{.Reviewed}}</td><td>{{.Persistent}}</td><td>{{.QuietUnverified}}</td><td>{{.Inconclusive}}</td></tr>{{else}}<tr><td colspan="5">No reviewed attempt.</td></tr>{{end}}</table><ul>{{range .Checks}}<li>Action revision {{.Revision}} · {{.Check}}</li>{{else}}<li>No additional feedback check.</li>{{end}}</ul><p>{{.Limitation}}</p>{{with .Findings}}<h4>Reviewed finding context</h4><p>{{.Status}} · Reviewed actions with finding {{.WithFinding}} · Without finding {{.WithoutFinding}}</p><table><tr><th>Reported finding category</th><th>Reviewed</th><th>Persistent</th><th>No signal (unverified)</th><th>Inconclusive</th><th>Latest revision / follow-up</th></tr>{{range .Categories}}<tr><td>{{.Kind}}</td><td>{{.Reviewed}}</td><td>{{.Persistent}}</td><td>{{.QuietUnverified}}</td><td>{{.Inconclusive}}</td><td>{{.LatestRevision}} · {{.FollowUp}}</td></tr>{{else}}<tr><td colspan="6">No eligible reported finding category.</td></tr>{{end}}</table><p>{{.Limitation}}</p>{{end}}{{end}}<h3>Historical evidence review checks</h3><p>{{.Recommendations.Status}} · Total {{.Recommendations.Total}}{{if .Recommendations.Truncated}} · Additional checks omitted{{end}}</p>{{range .Recommendations.Checks}}<p>{{.Kind}} · Action revision {{.ActionRevision}} · {{.Check}}</p>{{range .Matches}}<p>Matching numeric code {{.Code}} · Boot record {{.BootRecord}} · Evidence {{.EvidenceRecords}}</p>{{end}}{{else}}<p>No additional historical check available.</p>{{end}}{{end}}<h3>Prioritized evidence checks</h3><p>Review order is not causal probability or a remediation instruction. Total eligible checks: {{.ReviewQueueTotal}}.</p>{{if .ReviewQueueTruncated}}<p>Only the first 32 checks are displayed; additional eligible checks exist.</p>{{end}}{{range .ReviewQueue}}<p>{{.Kind}} · Boot records {{.BootRecords}} · Evidence records {{.EvidenceRecords}}. {{.Check}}</p>{{else}}<p>No eligible evidence checks.</p>{{end}}<h3>Repeated failure signatures</h3><p>Knowledge revision: {{.SignatureKnowledgeVersion}}. Repeated numeric stop codes do not establish a shared cause.</p>{{range .RepeatedSignatures}}<p>{{.Hex}} — {{.Name}} · {{.CandidateCount}} distinct boot candidates · Boot records {{.BootRecords}}. {{.NextCheck}}</p>{{else}}<p>No eligible repeated signature pattern.</p>{{end}}{{end}}{{with .TemporalEvidence}}<h2>Temporal evidence around boot observations</h2><p>{{.Status}} · Source {{.SourceClass}} · Eligible resource stream: {{.ResourceEligible}} · Eligible application stream: {{.ApplicationEligible}} · Boot candidates {{.Total}}{{if .Truncated}} (display limited){{end}}</p><p>{{.Limitation}}</p>{{with .RecurringContext}}<h3>Recurring diagnostic context</h3><p>{{.Status}} · Non-overlapping windows {{.IndependentWindows}} · Overlapping windows excluded {{.OverlappingWindows}}</p><p>{{.Limitation}}</p><table><tr><th>Pattern</th><th>Reviewable windows</th><th>Observed windows</th><th>Status</th><th>Boot records</th></tr>{{range .Patterns}}<tr><td>{{.Kind}}</td><td>{{.Reviewable}}</td><td>{{.Observed}}</td><td>{{.Status}}</td><td>{{.BootRecords}}</td></tr>{{else}}<tr><td colspan="5">No eligible recurring context comparison.</td></tr>{{end}}</table>{{end}}{{range .Boots}}<article><h3>Boot observation {{.Boot.At}} · System record {{.Boot.Record}}</h3><p>Nearest sample before: {{with .Before}}{{.At}} · CPU {{.CPU}} bp · RAM {{.RAM}} bp{{else}}Unavailable within window{{end}}</p><p>Same timestamp: {{with .Equal}}{{.At}} · CPU {{.CPU}} bp · RAM {{.RAM}} bp{{else}}No sample at exact timestamp{{end}}</p><p>Nearest sample after: {{with .After}}{{.At}} · CPU {{.CPU}} bp · RAM {{.RAM}} bp{{else}}Unavailable within window{{end}}</p><h4>Prior sustained resource pressure</h4>{{with .PriorPressure}}<p>{{.Status}} · Samples {{.SampleCount}} · Gaps over two minutes {{.Gaps}}</p><p>CPU: {{.CPU.Status}} · High samples {{.CPU.HighSamples}}{{with .CPU.LatestQualifyingRun}} · Latest qualifying run {{.Start}} to {{.End}} · {{.Samples}} samples · {{.SpanSeconds}} seconds · Peak {{.Peak}} bp{{end}}</p><p>RAM: {{.RAM.Status}} · High samples {{.RAM.HighSamples}}{{with .RAM.LatestQualifyingRun}} · Latest qualifying run {{.Start}} to {{.End}} · {{.Samples}} samples · {{.SpanSeconds}} seconds · Peak {{.Peak}} bp{{end}}</p><p>{{.Limitation}}</p>{{end}}<p>Nearby application crash markers: {{.ApplicationTotal}}{{if .ApplicationTruncated}} (display limited){{end}}</p>{{range .Applications}}<p>Application record {{.Record}} · {{.At}} · {{.Relation}}</p>{{end}}</article>{{else}}<p>No eligible boot timeline.</p>{{end}}{{end}}{{with .InvestigationPlan}}<h2>Prioritized investigation plan</h2><p>{{.Status}} · Source {{.SourceClass}} · Total {{.Total}}{{if .Truncated}} (display limited){{end}}</p><ol>{{range .Checks}}<li><strong>{{.Kind}}</strong> · {{.Fact}}<p>{{.Check}}</p></li>{{else}}<li>No additional supported investigation check.</li>{{end}}</ol><h3>Supporting evidence references</h3><p>References identify retained report sections; missing times are not inferred. Coverage references identify evidence gaps, not supporting events.</p>{{range .Evidence}}<article><h4>{{.Kind}} · {{.Status}}</h4>{{with .Quality}}<p><strong>Evidence quality:</strong> {{.Class}} · {{.Reason}} Missing System marker times: {{.MissingMarkerTimes}}.</p>{{end}}<p>References: {{.Total}}{{if .Truncated}} (display limited){{end}}</p>{{range .Refs}}<p>{{.Section}}{{if .BootRecord}} · Boot {{.BootRecord}}{{end}}{{if .Record}} · Record {{.Record}}{{end}}{{if .Revision}} · Action revision {{.Revision}}{{end}}{{with .At}} · {{.}}{{end}}{{with .Until}} to {{.}}{{end}}</p>{{else}}<p>No retained reference.</p>{{end}}</article>{{else}}<p>No eligible supporting reference group.</p>{{end}}<h3>Missing evidence and collection advisor</h3>{{with .CollectionAdvisor}}<p>{{.Status}} · Total requests {{.Total}}{{if .Truncated}} (display limited){{end}}</p><ol>{{range .Items}}<li><strong>{{.Kind}}</strong> · {{.Category}} — {{.Request}}</li>{{else}}<li>No additional supported collection request.</li>{{end}}</ol><p>{{.Limitation}}</p>{{end}}<p>{{.Limitation}}</p>{{end}}<h2>Review findings</h2>{{range .Findings}}<article><h3>{{.Code}}</h3><p>{{.SourceClass}} {{with .At}} · {{.}}{{end}} · {{.Evidence}}</p><p>System record IDs {{.SystemRecords}} · Application record IDs {{.ApplicationRecords}} · Earlier matching application IDs {{.EarlierApplicationRecords}}</p>{{if or (eq .Code "current_resource_pressure") (eq .Code "resource_pressure_before_boot_observation")}}<p>CPU {{.CPU}} bp · RAM {{.RAM}} bp · OS volume {{.Disk}} bp (100 bp = 1%)</p>{{end}}<p><strong>Next check:</strong> {{.NextCheck}}</p></article>{{else}}<p>No supported review finding; not proof of health.</p>{{end}}{{with .ContextHypotheses}}<h2>Signature-linked investigation hypotheses</h2><p>{{.Status}} · {{.Source}} · Total {{.Total}} · Omitted {{.Omitted}}</p><p>{{.Limitation}}</p><table><tr><th>Review direction</th><th>Selected numeric code / Boot records</th><th>Reported action revision</th><th>Confirmation check</th></tr>{{range .Items}}<tr><td>{{.Kind}}</td><td>{{.Code}} · {{.BootRecords}}</td><td>{{if .ActionRevision}}{{.ActionRevision}}{{end}}</td><td>{{.Check}}</td></tr>{{else}}<tr><td colspan="4">No supported signature-linked hypothesis.</td></tr>{{end}}</table>{{end}}<h2>Investigation hypotheses</h2><p>Priorities are review order, not causal probability. Finding indices in the JSON are zero-based.</p>{{range .Hypotheses}}<article><h3>{{.Code}}</h3><p>{{.SourceClass}} · {{.ReviewPriority}} · {{.EvidenceStrength}}</p><p>Supporting finding indices {{.Supporting}} · Counterevidence indices {{.CounterEvidence}}</p>{{range .Limitations}}<p>{{.}}</p>{{end}}<p>Missing evidence:</p><ul>{{range .MissingEvidence}}<li>{{.}}</li>{{end}}</ul><p><strong>Next check:</strong> {{.NextCheck}}</p></article>{{else}}<p>No supported hypothesis; not proof of health.</p>{{end}}</html>`))

func (a *app) unifiedDiagnosticsPage(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readUnifiedDiagnostics(w,r);ok {
		w.Header().Set("Content-Type","text/html; charset=utf-8")
		_ = unifiedDiagnosticTemplate.Execute(w,out)
	}
}
