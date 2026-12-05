package main

import (
	"html/template"
	"net/http"
	"time"
)

type SecurityDashboardSource struct {
	Source string `json:"source"`
	AssessmentAvailable bool `json:"assessment_available"`
	MappingStatus string `json:"mapping_status"`
	RiskStatus string `json:"risk_metadata_status"`
	Eligible int `json:"eligible_inventory_devices"`
	Assessed int `json:"assessed_against_rules"`
	Unassessed int `json:"eligible_unassessed"`
	MatchingDevices int `json:"devices_with_potential_matches"`
	Urgent int `json:"urgent_cve_groups"`
	Elevated int `json:"elevated_cve_groups"`
	EvidenceReview int `json:"evidence_review_cve_groups"`
	Standard int `json:"standard_cve_groups"`
	Priorities []SecurityPriority `json:"positive_priority_groups"`
	Open int `json:"open_incidents"`
	High int `json:"historical_high_incidents"`
	Supported int `json:"currently_supported_incidents"`
	Unacknowledged int `json:"unacknowledged"`
	AwaitingAssignment int `json:"awaiting_assignment"`
	Assigned int `json:"assigned"`
	Investigating int `json:"investigating"`
	AwaitingReassessment int `json:"awaiting_reassessment"`
	OtherStage int `json:"other_workflow_stage"`
	ReassessmentPersistent int `json:"reassessment_potential_match_persists"`
	ReassessmentNoMatch int `json:"reassessment_no_exact_match_unverified"`
	ReassessmentInconclusive int `json:"reassessment_inconclusive_or_unavailable"`
	SLAOverdue int `json:"sla_overdue_incidents"`
	SLAInvalid int `json:"sla_invalid_evidence_incidents"`
	SLAUnqueued int `json:"sla_unqueued_overdue_milestones"`
	EscalationsQueued int `json:"recorded_sla_escalations"`
	Pending int `json:"retained_security_notifications_pending"`
	Failed int `json:"retained_security_notifications_failed"`
	ReceiverAccepted int `json:"retained_security_notifications_receiver_accepted"`
	OtherDelivery int `json:"retained_security_notifications_other"`
	Recommendations []string `json:"management_review_actions"`
}

type SecurityDashboardReport struct {
	AsOf time.Time `json:"as_of"`
	AssessmentStatus string `json:"assessment_status"`
	Coverage ExposureCoverage `json:"inventory_coverage"`
	Sources []SecurityDashboardSource `json:"sources"`
	LastEvaluation *SecurityEvaluation `json:"last_incident_evaluation,omitempty"`
	Limitation string `json:"limitation"`
}

func makeSecurityDashboard(s State,now time.Time) SecurityDashboardReport {
	e:=makeAdvisoryExposure(s,now)
	p:=securityPrioritiesFromExposure(s,e,now)
	i:=securityIncidentReportFromPriorities(s,p,now)
	sla:=makeSecuritySLAReport(s,now)
	r:=SecurityDashboardReport{AsOf:now,AssessmentStatus:e.Status,Coverage:e.Coverage,Sources:[]SecurityDashboardSource{},LastEvaluation:i.LastEvaluation,Limitation:"Lab management evidence, not verified security posture, patch compliance or a composite risk score. Distinct matching devices are counted within each source; CVE groups and incident cohorts can overlap and must not be summed as affected devices. Missing and unassessed inventory, or no exact matches, do not establish safety. Historical incidents and SLA markers are separate from current evidence. Receiver acceptance does not establish human delivery. Reassessment counts describe incidents, not device totals."}
	rows:=map[string]*SecurityDashboardSource{}
	for _,source:=range []string{advisoryCurated,sourceFixture,"unknown"} {
		rows[source]=&SecurityDashboardSource{Source:source,MappingStatus:"assessment_unavailable",RiskStatus:"assessment_unavailable",Priorities:[]SecurityPriority{},Recommendations:[]string{}}
	}
	rowFor:=func(source string)*SecurityDashboardSource {
		if row,ok:=rows[source];ok { return row }
		return rows["unknown"]
	}
	for _,v:=range e.Sources {
		x:=rowFor(v.Source)
		x.MappingStatus=v.Status
		x.AssessmentAvailable=v.Status=="ready" && v.Assessed>0
		x.Eligible,x.Assessed,x.Unassessed,x.MatchingDevices=v.Eligible,v.Assessed,v.Unassessed,v.MatchingDevices
	}
	for _,v:=range p.Sources {
		x:=rowFor(v.Source)
		x.RiskStatus=v.RiskStatus
		x.Priorities=v.Items
		for _,g:=range v.Items {
			switch g.Queue {
			case "urgent_review": x.Urgent++
			case "elevated_review": x.Elevated++
			case "evidence_review": x.EvidenceReview++
			case "standard_review": x.Standard++
			}
		}
	}
	for _,v:=range i.Incidents {
		if v.Status!="open" { continue }
		x:=rowFor(v.Source)
		x.Open++
		if v.Severity=="high" { x.High++ }
		if v.EvidenceState=="currently_supported" { x.Supported++ }
		x.EscalationsQueued+=len(v.SLAEvents)
		switch v.WorkflowState().Stage {
		case "unacknowledged": x.Unacknowledged++
		case "acknowledged": x.AwaitingAssignment++
		case "assigned": x.Assigned++
		case "investigating": x.Investigating++
		case "awaiting_reassessment":
			x.AwaitingReassessment++
			switch makeSecurityReassessment(s,v.SecurityIncident,now).Status {
			case "potential_match_persists": x.ReassessmentPersistent++
			case "cohort_no_exact_match_unverified": x.ReassessmentNoMatch++
			default: x.ReassessmentInconclusive++
			}
		default: x.OtherStage++
		}
	}
	for _,v:=range sla.Incidents {
		x:=rowFor(v.Source)
		if v.Status=="overdue" { x.SLAOverdue++ }
		if v.Status=="invalid_evidence" { x.SLAInvalid++ }
		for _,d:=range v.Deadlines { if d.Status=="overdue" && d.EscalatedAt==nil { x.SLAUnqueued++ } }
	}
	for _,v:=range s.Notifications {
		if v.Rule!=securityIncidentRule && v.Rule!=securitySLARule { continue }
		x:=rowFor(v.Source)
		switch v.Status {
		case "pending": x.Pending++
		case "failed": x.Failed++
		case "delivered": x.ReceiverAccepted++
		default: x.OtherDelivery++
		}
	}
	for _,source:=range []string{advisoryCurated,sourceFixture,"unknown"} {
		x:=rows[source]
		if source=="unknown" && x.Open==0 && x.Pending+x.Failed+x.ReceiverAccepted+x.OtherDelivery==0 { continue }
		if !x.AssessmentAvailable || x.Unassessed>0 { x.Recommendations=append(x.Recommendations,"Review inventory coverage and current advisory mappings before interpreting match counts.") }
		if x.RiskStatus!="ready" || x.EvidenceReview>0 { x.Recommendations=append(x.Recommendations,"Review missing or unusable severity and exploitation evidence.") }
		if x.Urgent>0 || x.Elevated>0 { x.Recommendations=append(x.Recommendations,"Review positive priority groups and validate applicability with the assigned team.") }
		if x.Unacknowledged+x.AwaitingAssignment>0 { x.Recommendations=append(x.Recommendations,"Acknowledge and assign pending investigations.") }
		if x.ReassessmentPersistent>0 { x.Recommendations=append(x.Recommendations,"Investigate persistent potential matches after reported actions.") }
		if x.ReassessmentInconclusive>0 { x.Recommendations=append(x.Recommendations,"Review reassessment evidence gaps and obtain fresh eligible inventory.") }
		if x.ReassessmentNoMatch>0 { x.Recommendations=append(x.Recommendations,"Independently verify reported remediation; no exact match is not closure.") }
		if x.SLAOverdue+x.SLAInvalid+x.SLAUnqueued>0 { x.Recommendations=append(x.Recommendations,"Review overdue milestones, invalid workflow evidence and unqueued escalations.") }
		if x.Failed>0 { x.Recommendations=append(x.Recommendations,"Investigate retained failed notification deliveries.") }
		r.Sources=append(r.Sources,*x)
	}
	return r
}

func (a *app) readSecurityDashboard(w http.ResponseWriter,r *http.Request)(SecurityDashboardReport,bool) {
	if !a.admin(w,r) { return SecurityDashboardReport{},false }
	a.s.mu.Lock()
	out:=makeSecurityDashboard(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}

func (a *app) getSecurityDashboard(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readSecurityDashboard(w,r);ok { jsonOut(w,200,out) }
}

var securityDashboardTemplate=template.Must(template.New("security-dashboard").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Unified security intelligence</title><style>body{font:16px system-ui;max-width:1200px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%;margin:1rem 0}td,th{text-align:left;padding:.5rem;border-bottom:1px solid #ddd}th{background:#e8edf4}.scroll{overflow:auto}p{line-height:1.5}section{border-top:1px solid #ddd;margin-top:2rem}a{color:#195c9c}</style><nav><a href="/lab/management-report">Operational summary</a> · <a href="/lab/security-dashboard">JSON</a> · <a href="/lab/security-incidents-report">Incident workbench</a> · <a href="/lab/security-sla-report">SLA review</a> · <a href="/lab/advisory-exposure-report">Exposure details</a></nav><h1>Unified security intelligence</h1><p>{{.AsOf}} · {{.AssessmentStatus}}</p><p>{{.Limitation}}</p><h2>Fleet inventory coverage</h2>{{if eq .AssessmentStatus "scan_limit_exceeded"}}<p>Registered devices: {{.Coverage.Registered}}. Scan skipped; coverage unavailable.</p>{{else}}<p>Registered {{.Coverage.Registered}} · Enabled {{.Coverage.Enabled}} · Disabled {{.Coverage.Disabled}} · Eligible {{.Coverage.Eligible}}</p><p>Missing {{.Coverage.Missing}} · Invalid {{.Coverage.Invalid}} · Stale/future {{.Coverage.Stale}} · Incomplete {{.Coverage.Incomplete}}</p>{{end}}{{with .LastEvaluation}}<p>Last security evaluation {{.At}} · {{.Status}} · Suppressed new groups {{.SuppressedNewGroups}}</p>{{end}}{{range .Sources}}<section><h2>{{.Source}}</h2><p>Mapping {{.MappingStatus}} · Risk metadata {{.RiskStatus}}</p>{{if .AssessmentAvailable}}<p>Eligible {{.Eligible}} · Assessed {{.Assessed}} · Unassessed {{.Unassessed}} · Distinct devices with potential matches {{.MatchingDevices}}</p>{{else}}<p>Rule assessment unavailable; match counts must not be interpreted as zero risk. Eligible {{.Eligible}} · Unassessed {{.Unassessed}}</p>{{end}}<h3>Positive review queues</h3><p>Urgent {{.Urgent}} · Elevated {{.Elevated}} · Evidence review {{.EvidenceReview}} · Standard {{.Standard}}</p><div class="scroll"><table><tr><th>CVE</th><th>Potential matching devices</th><th>Queue</th><th>Reason</th></tr>{{range .Priorities}}<tr><td>{{.CVE}}</td><td>{{.MatchingDevices}}</td><td>{{.Queue}}</td><td>{{.Reason}}</td></tr>{{else}}<tr><td colspan="4">No positive groups reported; not proof of safety.</td></tr>{{end}}</table></div><h3>Incident operations</h3><p>Open {{.Open}} · Historical high {{.High}} · Currently supported {{.Supported}}</p><p>Unacknowledged {{.Unacknowledged}} · Awaiting assignment {{.AwaitingAssignment}} · Assigned {{.Assigned}} · Investigating {{.Investigating}} · Awaiting reassessment {{.AwaitingReassessment}} · Other {{.OtherStage}}</p><h3>Reassessment evidence (incidents)</h3><p>Persistent match {{.ReassessmentPersistent}} · No exact match, unverified {{.ReassessmentNoMatch}} · Inconclusive/unavailable {{.ReassessmentInconclusive}}</p><h3>SLA and notification delivery</h3><p>Overdue incidents {{.SLAOverdue}} · Invalid evidence {{.SLAInvalid}} · Unqueued overdue milestones {{.SLAUnqueued}} · Recorded escalations {{.EscalationsQueued}}</p><p>Retained pending {{.Pending}} · Failed {{.Failed}} · Receiver accepted {{.ReceiverAccepted}} · Other {{.OtherDelivery}}</p><h3>Management review actions</h3><ul>{{range .Recommendations}}<li>{{.}}</li>{{else}}<li>No rule-triggered review action; not a safety determination.</li>{{end}}</ul></section>{{end}}</html>`))

func (a *app) securityDashboardPage(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readSecurityDashboard(w,r);ok {
		w.Header().Set("Content-Type","text/html; charset=utf-8")
		_ = securityDashboardTemplate.Execute(w,out)
	}
}
