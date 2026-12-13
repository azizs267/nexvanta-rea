package main

import (
	"html/template"
	"net/http"
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

type FleetWorkspaceReport struct {
	Source string `json:"source_class"`
	Code uint32 `json:"code"`
	Status string `json:"status"`
	ClusterStatus string `json:"cluster_status"`
	CurrentMembers int `json:"current_matching_members"`
	Workspace *restartknowledge.ClusterWorkspace `json:"workspace,omitempty"`
	Followups *restartknowledge.FollowupReport `json:"followups,omitempty"`
	Escalation *restartknowledge.WorkspaceEscalation `json:"escalation,omitempty"`
	Accountability *restartknowledge.AccountabilityReport `json:"accountability,omitempty"`
	CollectionTracking *restartknowledge.CollectionTracking `json:"collection_tracking,omitempty"`
	Readiness *restartknowledge.InvestigationReadiness `json:"investigation_readiness,omitempty"`
	ActionPlan *restartknowledge.WorkspaceActionPlan `json:"investigation_actions,omitempty"`
	Assignments *restartknowledge.AssignmentReport `json:"investigation_assignments,omitempty"`
	Execution *restartknowledge.ExecutionReport `json:"investigation_execution,omitempty"`
	Resolution *restartknowledge.ResolutionReport `json:"diagnostic_resolution,omitempty"`
	Conclusion *restartknowledge.DiagnosticConclusion `json:"diagnostic_conclusion,omitempty"`
	DiagnosticReport *restartknowledge.WorkspaceDiagnosticReport `json:"diagnostic_report,omitempty"`
	GapDispositions *restartknowledge.GapDispositionReport `json:"evidence_gap_dispositions,omitempty"`
	Limitation string `json:"limitation"`
}

// Validate every retained record and reject duplicate source/code keys.
func workspaceIndex(s State, sel restartknowledge.ClusterSelector, now time.Time) (int,bool) {
	if len(s.ClusterWorkspaces)>restartknowledge.WorkspaceLimit{return -1,false}
	type key struct{source string;code uint32}
	seen:=map[key]bool{}
	index:=-1
	for i,w:=range s.ClusterWorkspaces{
		k:=key{w.Source,w.Code}
		if seen[k]||!restartknowledge.ValidWorkspace(w,now){return -1,false}
		seen[k]=true
		if w.Source==sel.Source&&w.Code==sel.Code{index=i}
	}
	return index,true
}

func workspaceReport(s State,sel restartknowledge.ClusterSelector,now time.Time)FleetWorkspaceReport{
	out:=FleetWorkspaceReport{Source:sel.Source,Code:sel.Code,Status:"history_invalid",Limitation:"Lab administrator reported reviews only, not evidence of inspection, executed maintenance or verified repair. History may include former members. Current membership is recomputed. No automatic remediation or closure."}
	i,ok:=workspaceIndex(s,sel,now)
	if !ok{return out}
	d:=makeFleetClusterDetail(s,sel,now)
	out.ClusterStatus=d.Status
	out.CurrentMembers=d.Total
	out.Status="not_opened"
	if i>=0{
		w:=s.ClusterWorkspaces[i]
		w.Reviews=append([]restartknowledge.WorkspaceReview{},w.Reviews...)
		w.Acknowledgements=append([]restartknowledge.Acknowledgement{},w.Acknowledgements...)
		w.CollectionHistory=append([]restartknowledge.CollectionEvent{},w.CollectionHistory...)
		w.AssignmentHistory=append([]restartknowledge.AssignmentEvent{},w.AssignmentHistory...)
		w.ExecutionHistory=append([]restartknowledge.ExecutionEvent{},w.ExecutionHistory...)
		w.ResolutionHistory=append([]restartknowledge.ResolutionEvent{},w.ResolutionHistory...)
		w.GapDispositionHistory=append([]restartknowledge.GapDispositionEvent{},w.GapDispositionHistory...)
		out.Workspace=&w
		followups:=makeWorkspaceFollowups(s,w,now)
		out.Followups=&followups
		escalation:=restartknowledge.ReviewWorkspaceEscalation(w,followups,now)
		out.Escalation=&escalation
		accountability:=restartknowledge.ReviewAccountability(w,followups,now)
		out.Accountability=&accountability
		tracking:=makeCollectionTrackingReport(s,w,followups,now)
		out.CollectionTracking=&tracking
		readiness:=restartknowledge.ReviewInvestigationReadiness(w,followups,tracking,now)
		out.Readiness=&readiness
		actions:=restartknowledge.PlanReadinessActions(readiness)
		out.ActionPlan=&actions
		assignments:=restartknowledge.ReviewAssignments(w,followups,tracking,now)
		out.Assignments=&assignments
		execution:=restartknowledge.ReviewExecution(w,followups,tracking,now)
		out.Execution=&execution
		resolution:=restartknowledge.ReviewResolutionTracking(w,followups,tracking,now)
		out.Resolution=&resolution
		diagnosticReport:=restartknowledge.ReviewWorkspaceDiagnosticReport(w,followups,tracking,now)
		for j:=range diagnosticReport.Endpoints{
			endpoint:=&diagnosticReport.Endpoints[j]
			hypothesis:=makeSelectedHypothesisEvidence(s,endpoint.Device,w.Source,w.Code,now)
			endpoint.SelectedHypothesis=&hypothesis
			confirmation:=restartknowledge.ReviewEndpointHypothesisConfirmation(*endpoint,w.Source,w.Code,now)
			endpoint.HypothesisConfirmation=&confirmation
		}
		out.DiagnosticReport=&diagnosticReport
		dispositions:=restartknowledge.ReviewGapDispositions(w,followups,diagnosticReport,now)
		out.GapDispositions=&dispositions
		out.Conclusion=&diagnosticReport.Conclusion
		out.Status="retained_history"
	}
	return out
}

func applyFleetWorkspace(s State,sel restartknowledge.ClusterSelector,in restartknowledge.WorkspaceRequest,now time.Time)(State,*restartknowledge.ClusterWorkspace,int){
	i,ok:=workspaceIndex(s,sel,now)
	if !ok||len(s.Devices)>restartknowledge.PeerSignatureLimit{return s,nil,409}
	rows,_:=fleetClusterInputs(s,now)
	d:=restartknowledge.SelectClusterDetail(sel,rows)
	present:=d.Status=="review_available"&&d.Total>=2
	member:=false
	if present&&in.Device!=""{
		for _,r:=range rows{
			if r.Device!=in.Device||r.Source!=sel.Source{continue}
			for _,c:=range r.Codes{if c==sel.Code{member=true;break}}
		}
	}
	var current *restartknowledge.ClusterWorkspace
	if i>=0{current=&s.ClusterWorkspaces[i]}else if len(s.ClusterWorkspaces)>=restartknowledge.WorkspaceLimit{return s,nil,409}
	w,code:=restartknowledge.ChangeWorkspace(current,sel.Source,sel.Code,in,present,member,now)
	if code!=200{return s,nil,code}
	next:=s
	next.ClusterWorkspaces=append([]restartknowledge.ClusterWorkspace{},s.ClusterWorkspaces...)
	if i>=0{next.ClusterWorkspaces[i]=*w}else{next.ClusterWorkspaces=append(next.ClusterWorkspaces,*w)}
	return next,w,200
}

func workspaceSelector(w http.ResponseWriter,r *http.Request)(restartknowledge.ClusterSelector,bool){
	sel,ok:=restartknowledge.ParseClusterSelector(r.PathValue("source"),r.PathValue("code"),"")
	if !ok||r.URL.RawQuery!=""{fail(w,422,"invalid workspace selector");return restartknowledge.ClusterSelector{},false}
	return sel,true
}

func (a *app) readFleetWorkspace(w http.ResponseWriter,r *http.Request)(FleetWorkspaceReport,bool){
	if !a.admin(w,r){return FleetWorkspaceReport{},false}
	sel,ok:=workspaceSelector(w,r);if !ok{return FleetWorkspaceReport{},false}
	a.s.mu.Lock()
	out:=workspaceReport(a.s.s,sel,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}

func (a *app) getFleetWorkspace(w http.ResponseWriter,r *http.Request){
	if out,ok:=a.readFleetWorkspace(w,r);ok{jsonOut(w,200,out)}
}

func (a *app) changeFleetWorkspace(w http.ResponseWriter,r *http.Request){
	if !a.admin(w,r){return}
	if r.Header.Get("Origin")!=""||r.Header.Get("Sec-Fetch-Site")!=""{fail(w,403,"browser mutation not supported");return}
	sel,ok:=workspaceSelector(w,r);if !ok{return}
	var in restartknowledge.WorkspaceRequest
	if !decode(w,r,&in){return}
	a.s.mu.Lock();defer a.s.mu.Unlock()
	next,out,code:=applyFleetWorkspace(a.s.s,sel,in,time.Now().UTC())
	if code!=200{fail(w,code,"workspace request rejected");return}
	if a.s.save(next)!=nil{fail(w,503,"workspace persistence unavailable");return}
	jsonOut(w,200,out)
}

var fleetWorkspaceTemplate=template.Must(template.New("fleet-workspace").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Fleet investigation workspace</title><style>body{font:16px system-ui;max-width:1000px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%}td,th{padding:.5rem;text-align:left;border-bottom:1px solid #ddd}</style><nav><a href="/lab/fleet-cluster-report/{{.Source}}/{{.Code}}">Cluster members</a> · <a href="/lab/fleet-workspace/{{.Source}}/{{.Code}}">JSON</a></nav><h1>Fleet investigation workspace</h1><p>{{.Source}} · Numeric stop code {{.Code}} · {{.Status}}</p><p>Current cluster {{.ClusterStatus}} · Current matching members {{.CurrentMembers}}</p><p>{{.Limitation}}</p>{{with .Workspace}}<p>Opened {{.OpenedAt}} · Revision {{.Revision}}</p><h2>Retained operator review history</h2><table><tr><th>Revision</th><th>Recorded at</th><th>Historical endpoint</th><th>Reported finding</th></tr>{{range .Reviews}}<tr><td>{{.Revision}}</td><td>{{.At}}</td><td>{{.Device}}</td><td>{{.Finding}}</td></tr>{{else}}<tr><td colspan="4">No review recorded.</td></tr>{{end}}</table>{{else}}<p>No valid retained workspace available.</p>{{end}}{{with .Followups}}<h2>Coordinated maintenance follow-up</h2><p>{{.Status}} · Requested endpoints {{.Total}} · Pending task {{.Pending}} · Assigned {{.Assigned}} · Investigating {{.Investigating}} · Awaiting reassessment {{.Awaiting}} · Unavailable {{.Unavailable}} · Later activity {{.LaterActivity}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint / latest request</th><th>Restart task context</th><th>Reassessment</th><th>Later activity</th><th>Post-request action review</th></tr>{{range .Rows}}<tr><td>{{.Device}} · {{.RequestedAt}} · Request revision {{.RequestRevision}} · Retained requests {{.Requests}}</td><td>{{.Status}}{{if .TaskID}} · <a href="/lab/maintenance-report/{{.Device}}">{{.TaskID}}</a> · {{.Stage}} · Revision {{.TaskRevision}}{{end}}</td><td>{{.Reassessment}}</td><td>{{.ActivityAfterRequest}}</td><td>{{with .ActionReview}}<strong>{{.Status}}</strong>{{if .Basis}} · {{.Basis}} · Action revision {{.ActionRevision}}{{end}}{{with .ActionAt}}<p>Reported action {{.}}</p>{{end}}{{with .ReviewedAt}}<p>Retained review {{.}}</p>{{end}}{{if .Outcome}}<p>{{.Outcome}}</p>{{end}}<p>{{.Check}}</p>{{end}}{{with .SignatureReview}}<h4>Selected cluster signature review</h4><p>{{.Status}} · Matching boot observations {{.MatchingObservations}}</p><p>{{.Check}}</p>{{end}}</td></tr>{{else}}<tr><td colspan="5">No retained follow-up request.</td></tr>{{end}}</table>{{end}}{{with .Escalation}}<h2>Prioritized endpoint escalation review</h2><p>{{.Status}} · Candidate endpoints {{.Total}} · Omitted {{.Omitted}}</p><p>{{.Limitation}}</p><ol>{{range .Items}}<li><strong>{{.Device}}</strong> · {{.Priority}}<p>Latest request {{.RequestedAt}} · Revision {{.RequestRevision}}</p><ul>{{range .Reasons}}<li>{{.Kind}} · {{.Check}}</li>{{end}}</ul></li>{{else}}<li>No supported endpoint review item.</li>{{end}}</ol>{{end}}{{with .Accountability}}<h2>Escalation acknowledgement and accountability</h2><p>{{.Status}} · Acknowledgement revision {{.Revision}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint</th><th>Request revision / reason context</th><th>Review status</th><th>Reported owner</th></tr>{{range .Rows}}<tr><td>{{.Device}}</td><td>{{.RequestRevision}} · {{.Context}}</td><td>{{.Status}}{{if .ChangeReason}} · {{.ChangeReason}}{{end}}{{with .Collection}}<details><summary>Evidence collection recommendations · {{.Status}}</summary><p>{{.Limitation}}</p><p>Requests {{.Total}}{{if .Truncated}} · Display limited{{end}}</p><ul>{{range .Items}}<li>{{.Kind}} · {{.Request}}</li>{{else}}<li>No supported additional collection request.</li>{{end}}</ul></details>{{end}}{{with .Triage}}<p>Diagnostic change triage: {{.Primary}} · {{.Status}}</p><p>{{.Check}}</p>{{if .Categories}}<p>Categories: {{range .Categories}}{{.}} · {{end}}</p>{{end}}{{end}}{{with .Delta}}<details><summary>Diagnostic evidence delta · {{.Status}}</summary><p>Selected code {{.Code}}. {{.Limitation}}</p><table><tr><th>Change</th><th>Previous</th><th>Current</th></tr>{{range .Changes}}<tr><td>{{.Kind}}</td><td>{{.Before}}</td><td>{{.After}}</td></tr>{{else}}<tr><td colspan="3">No specific before/after change available.</td></tr>{{end}}</table></details>{{end}}</td><td>{{with .Current}}{{.Owner}} · {{.At}}{{end}}</td></tr>{{else}}<tr><td colspan="4">No current acknowledgement context.</td></tr>{{end}}</table><h3>Retained acknowledgement history</h3><table><tr><th>Revision / recorded at</th><th>Endpoint</th><th>Request revision / reason context</th><th>Reported owner</th></tr>{{range .History}}<tr><td>{{.Revision}} · {{.At}}</td><td>{{.Device}}</td><td>{{.RequestRevision}} · {{.Context}}</td><td>{{.Owner}}</td></tr>{{else}}<tr><td colspan="4">No retained acknowledgement.</td></tr>{{end}}</table>{{end}}{{with .CollectionTracking}}<h2>Evidence collection tracking</h2><p>{{.Status}} · Collection revision {{.Revision}}</p><p>{{.Limitation}}</p><p>Pending receipt {{.Requested}} · Pending reported review {{.Received}} · Review reported {{.Reviewed}} · Gap reported {{.Gaps}} · Superseded {{.Superseded}}</p><table><tr><th>Collection / endpoint</th><th>Request / evidence kind</th><th>Stage</th><th>Current request / changed context</th><th>Eligible System snapshot</th><th>Receipt correlation</th><th>Evidence quality</th><th>Updated</th></tr>{{range .Items}}<tr><td>{{.CollectionID}} · {{.Device}}</td><td>{{.RequestRevision}} · {{.Kind}}</td><td>{{.Stage}}</td><td>{{.CurrentRequest}} / {{.EvidenceChanged}}</td><td>{{.SystemSnapshotAvailable}}</td><td>{{with .ReceiptReview}}{{.Status}}{{with .CollectedAt}}<p>Collected {{.}}</p>{{end}}{{with .ReceivedAt}}<p>Received {{.}}</p>{{end}}<p>{{.Limitation}}</p>{{end}}</td><td>{{with .EvidenceValidation}}{{.Status}}<p>Selected code {{.Code}} · Matching boot observations {{.MatchingBoots}} · Post-request boot observations {{.PostRequestBoots}} · Post-request marker records {{.PostRequestMarkers}}</p><p>{{.Check}}</p>{{end}}</td><td>{{.UpdatedAt}}</td></tr>{{else}}<tr><td colspan="8">No retained collection request.</td></tr>{{end}}</table><h3>Collection event history</h3><table><tr><th>Revision</th><th>Collection</th><th>Action</th><th>Recorded at</th></tr>{{range .History}}<tr><td>{{.Revision}}</td><td>{{.CollectionID}}</td><td>{{.Action}}</td><td>{{.At}}</td></tr>{{else}}<tr><td colspan="4">No retained event.</td></tr>{{end}}</table>{{end}}{{with .Readiness}}<h2>Investigation readiness</h2><p>{{.Status}} · Requirements {{.Total}} · Supported for bounded review {{.Supported}} · Pending {{.Pending}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint</th><th>Request revision</th><th>Evidence requirement</th><th>Currently recommended</th><th>Collection / reported stage</th><th>Evidence readiness</th></tr>{{range .Items}}<tr><td>{{.Device}}</td><td>{{.RequestRevision}}</td><td>{{.Kind}}</td><td>{{.Recommended}}</td><td>{{if .CollectionID}}{{.CollectionID}} · {{.Stage}}{{else}}Not requested{{end}}</td><td>{{.Status}}</td></tr>{{else}}<tr><td colspan="6">No supported requirement projection.</td></tr>{{end}}</table>{{end}}{{with .ActionPlan}}<h2>Investigation action sequence</h2><p>{{.Status}} · Pending requirements {{.Total}} · Review first {{.Ready}} · Deferred {{.Deferred}} · Omitted {{.Omitted}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint / Request revision</th><th>Requirement</th><th>Review order</th><th>Suggested check</th></tr>{{range .Items}}<tr><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}}{{if .CollectionID}} · Collection {{.CollectionID}}{{end}}</td><td>{{.Status}}{{if .BlockedByKind}} · Review {{.BlockedByKind}} first{{end}}</td><td>{{.Action}} · {{.Check}}</td></tr>{{else}}<tr><td colspan="4">No supported pending investigation action.</td></tr>{{end}}</table>{{end}}{{with .Assignments}}<h2>Investigation assignments</h2><p>{{.Status}} · Assignment revision {{.Revision}} · Current {{.Current}} · Review required {{.ReviewRequired}} · Omitted actions {{.Omitted}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint / Request</th><th>Requirement</th><th>Review order / Assignment</th><th>Suggested owner label</th><th>Current owner label</th></tr>{{range .Rows}}<tr><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}}</td><td>{{.Status}} · {{.AssignmentStatus}}</td><td>{{.SuggestedOwner}}</td><td>{{with .Current}}{{.Owner}}{{end}}</td></tr>{{else}}<tr><td colspan="5">No pending assignment actions.</td></tr>{{end}}</table><h3>Retained assignment records</h3><table><tr><th>Endpoint / Request</th><th>Requirement</th><th>Reported owner</th><th>Status</th><th>Recorded at</th></tr>{{range .Active}}<tr><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}}</td><td>{{.Owner}}</td><td>{{.Status}}</td><td>{{.At}}</td></tr>{{else}}<tr><td colspan="5">No active retained assignments.</td></tr>{{end}}</table>{{end}}{{with .Execution}}<h2>Investigation execution tracking</h2><p>{{.Status}} · Progress revision {{.Revision}} · Current not started {{.NotStarted}} · Started {{.Started}} · Finding reported {{.Findings}} · Review completion reported {{.Complete}} · Noncurrent progress {{.Retained}}</p><p>{{.Limitation}}</p><table><tr><th>Assignment / Endpoint</th><th>Requirement / Owner label</th><th>Assignment context</th><th>Reported progress</th><th>Reported finding</th><th>Independent evidence comparison</th><th>Updated</th></tr>{{range .Rows}}<tr><td>{{.Assignment.Revision}} · {{.Assignment.Device}}</td><td>{{.Assignment.Kind}} · {{.Assignment.Owner}}</td><td>{{.AssignmentStatus}}</td><td>{{.Progress.Stage}}</td><td>{{.Progress.Finding}}{{with .FindingAt}}<p>Reported {{.}}</p>{{end}}</td><td>{{with .Comparison}}{{.Status}} · {{.Timing}}<p>{{.Observation}}</p><p>{{.Check}}</p>{{else}}No reported finding.{{end}}</td><td>{{.Progress.UpdatedAt}}</td></tr>{{else}}<tr><td colspan="7">No retained investigation progress.</td></tr>{{end}}</table>{{with .ConflictReview}}<h3>Diagnostic conflict review queue</h3><p>{{.Status}} · Pending reviews {{.Total}} · Omitted {{.Omitted}} · Historical findings {{.Historical}} · No targeted review {{.NoTargetedReview}}</p><p>{{.Limitation}}</p><table><tr><th>Assignment revision</th><th>Reported finding / Time</th><th>Comparison / Timing</th><th>Targeted review</th></tr>{{range .Items}}<tr><td>{{.AssignmentRevision}}</td><td>{{.Finding}} · {{.ReportedAt}}</td><td>{{.ComparisonStatus}} · {{.Timing}}</td><td>{{.Kind}} · {{.Check}}</td></tr>{{else}}<tr><td colspan="4">No targeted conflict review available.</td></tr>{{end}}</table>{{end}}{{end}}{{with .Resolution}}<h2>Diagnostic re-investigation tracking</h2><p>{{.Status}} · Revision {{.Revision}} · Current progress {{.Current}} · Noncurrent progress {{.Retained}} · Omitted targets {{.Omitted}}</p><p>{{.Limitation}}</p><table><tr><th>Assignment / Original finding revision</th><th>Review kind</th><th>Reported stage</th><th>Revised finding</th><th>Independent revised comparison</th></tr>{{range .Rows}}<tr><td>{{.AssignmentRevision}} · {{.FindingRevision}}</td><td>{{.ReviewKind}}</td><td>{{.Stage}}</td><td>{{with .Progress}}{{.Finding}}{{end}}</td><td>{{with .RevisedComparison}}{{.Status}} · {{.Timing}}<p>{{.Check}}</p>{{end}}</td></tr>{{else}}<tr><td colspan="5">No current targeted review.</td></tr>{{end}}</table><h3>Noncurrent progress</h3><table><tr><th>Assignment / Finding revision</th><th>Reported stage / Finding</th><th>Updated</th></tr>{{range .Noncurrent}}<tr><td>{{.AssignmentRevision}} · {{.FindingRevision}}</td><td>{{.Stage}} · {{.Finding}}</td><td>{{.UpdatedAt}}</td></tr>{{else}}<tr><td colspan="3">No noncurrent progress.</td></tr>{{end}}</table>{{end}}{{with .Conclusion}}<h2>Diagnostic conclusion</h2><p>{{.Status}} · {{.Summary}}</p><p>{{.Limitation}}</p><h3>Review reasons</h3><ul>{{range .ReviewReasons}}<li>{{.}}</li>{{else}}<li>No specific review reason projected.</li>{{end}}</ul>{{with .Facts}}<table><tr><th>Diagnostic dimension</th><th>Bounded observations</th></tr><tr><td>Follow-up requests</td><td>{{.Requests}}</td></tr><tr><td>Evidence requirements</td><td>Supported {{.Supported}} · Pending {{.Pending}} · Total {{.Requirements}}</td></tr><tr><td>Original findings</td><td>Targeted {{.Targeted}} · Historical {{.Historical}} · No targeted review {{.NoTargeted}} · Omitted targets {{.Omitted}}</td></tr><tr><td>Re-investigation</td><td>Current {{.ResolutionCurrent}} · Completion reported {{.ResolutionComplete}} · Revised findings with bounded evidence {{.RevisedEvidence}}</td></tr><tr><td>Maintenance observations</td><td>Live persistence {{.LivePersistent}} · Retained persistence {{.RetainedPersistent}} · No signal unverified {{.Quiet}} · Context gap {{.MaintenanceGap}} · Pending observation {{.ObservationPending}} · No action reported {{.NoAction}}</td></tr><tr><td>Selected-code observations</td><td>Later code {{.LaterCode}} · Absence unverified {{.CodeAbsent}} · Signature gap {{.SignatureGap}}</td></tr></table>{{end}}{{end}}{{with .DiagnosticReport}}<h2>Endpoint diagnostic reports</h2><p>{{.Status}} · {{.Source}} · Selected code {{.Code}} · As of {{.AsOf}}</p><p>{{.Limitation}}</p>{{range .Endpoints}}<section><h3>Endpoint {{.Device}} · Request {{.RequestRevision}}</h3><p><a href="/lab/unified-diagnostics/{{.Device}}">Current endpoint diagnostics (JSON)</a> · <a href="/lab/diagnostic-hypotheses/{{.Device}}">Endpoint hypotheses (all eligible source contexts)</a></p><p>Requested {{.RequestedAt}} · {{.Conclusion.Status}} · {{.Conclusion.Summary}}</p><p>Task context {{.TaskStatus}} · Maintenance {{.ActionReview.Status}} · {{.ActionReview.Basis}}{{with .SignatureReview}} · Signature {{.Status}} · Matching observations {{.MatchingObservations}}{{end}}</p><h4>Investigation directions</h4><ul>{{range .Directions}}<li>{{.Reason}} · {{.Check}}</li>{{else}}<li>No specific direction projected.</li>{{end}}</ul>{{with .SelectedHypothesis}}<h4>Selected-code hypothesis evidence</h4><p>{{.Status}} · {{.Source}} · Code {{.Code}}{{with .CollectedAt}} · Collected {{.}}{{end}}{{with .ReceivedAt}} · Received {{.}}{{end}}</p><p>{{.Limitation}}</p><table><tr><th>Boot record / Observation</th><th>Numeric marker records</th><th>Prior update / Counter-context</th></tr>{{range .Boots}}<tr><td>{{.BootRecord}} · {{.At}}</td><td>{{.Markers}}</td><td>{{with .Update}}{{.At}} · Update records {{.Records}}{{if .EarlierBoots}}<p>Earlier same-code boots {{.EarlierBoots}} weaken a newly introduced signature explanation.</p>{{end}}{{else}}No eligible update association projected.{{end}}</td></tr>{{else}}<tr><td colspan="3">No selected-code boot references available.</td></tr>{{end}}</table>{{with .Hypotheses}}<p>{{.Status}} · Total {{.Total}} · Omitted {{.Omitted}}</p><table><tr><th>Review direction</th><th>Supporting boot records / Action revision</th><th>Confirmation check</th></tr>{{range .Items}}<tr><td>{{.Kind}}</td><td>{{.BootRecords}}{{if .ActionRevision}} · Action {{.ActionRevision}}{{end}}</td><td>{{.Check}}</td></tr>{{else}}<tr><td colspan="3">No signature-linked direction projected.</td></tr>{{end}}</table>{{end}}<ul>{{range .Confirmation}}<li>{{.}}</li>{{end}}</ul>{{end}}{{with .HypothesisConfirmation}}<h4>Hypothesis confirmation and evidence gaps</h4><p>{{.Status}} · Checks {{.Checks}} · Checks with matching bounded context {{.BoundedContext}} · Omitted hypotheses {{.OmittedHypotheses}}</p><p>{{.NextCheck}}</p><p>{{.Limitation}}</p>{{range .Rows}}<h5>{{.Kind}} · Boot records {{.BootRecords}}{{if .ActionRevision}} · Action {{.ActionRevision}}{{end}}</h5><table><tr><th>Confirmation check</th><th>Evidence gap / Context</th><th>Current collection reference</th></tr>{{range .Checks}}<tr><td>{{.Kind}} · {{.Check}}</td><td>{{.Status}}</td><td>{{.CollectionKind}}{{if .CollectionID}} · Collection {{.CollectionID}}{{end}}{{if .ReadinessStatus}}<p>{{.ReadinessStatus}} · {{.ReportedStage}}</p>{{end}}</td></tr>{{end}}</table>{{else}}<p>No confirmation checks projected.</p>{{end}}{{end}}<h4>Evidence requirements and references</h4><table><tr><th>Requirement / Collection</th><th>Evidence status / Reported stage</th><th>Independent receipt and validation</th></tr>{{range .Evidence}}<tr><td>{{.Kind}}{{if .CollectionID}} · {{.CollectionID}}{{end}}</td><td>{{.Status}} · {{.Stage}}</td><td>{{with .Receipt}}{{.Status}}{{with .CollectedAt}}<p>Collected {{.}}</p>{{end}}{{with .ReceivedAt}}<p>Received {{.}}</p>{{end}}{{end}}{{with .Validation}}<p>{{.Status}} · Selected code {{.Code}} · Matching boots {{.MatchingBoots}} · Later markers {{.PostRequestMarkers}}</p>{{end}}</td></tr>{{else}}<tr><td colspan="3">No requirement projected.</td></tr>{{end}}</table><h4>Recommended next actions</h4><table><tr><th>Requirement</th><th>Order</th><th>Check</th></tr>{{range .Actions}}<tr><td>{{.Kind}}</td><td>{{.Status}}{{if .BlockedByKind}} · Review {{.BlockedByKind}} first{{end}}</td><td>{{.Check}}</td></tr>{{else}}<tr><td colspan="3">No pending action projected.</td></tr>{{end}}</table><h4>Reported investigation activities</h4><table><tr><th>Assignment / Stage</th><th>Finding</th><th>Independent comparison</th></tr>{{range .Activities}}<tr><td>{{.Assignment.Revision}} · {{.AssignmentStatus}} · {{.Progress.Stage}}</td><td>{{.Progress.Finding}}{{with .FindingAt}} · {{.}}{{end}}</td><td>{{with .Comparison}}{{.Status}} · {{.Timing}}{{end}}</td></tr>{{else}}<tr><td colspan="3">No current-request activity projected.</td></tr>{{end}}</table><h4>Targeted re-investigations</h4><p>Omitted targets {{.Conclusion.Facts.Omitted}}</p><table><tr><th>Assignment / Finding revision</th><th>Reported stage / Revised finding</th><th>Independent comparison</th></tr>{{range .Resolutions}}<tr><td>{{.AssignmentRevision}} · {{.FindingRevision}}</td><td>{{.ReviewKind}} · {{.Stage}}{{with .Progress}} · {{.Finding}}{{end}}</td><td>{{with .RevisedComparison}}{{.Status}} · {{.Timing}}{{end}}</td></tr>{{else}}<tr><td colspan="3">No displayed targeted re-investigation.</td></tr>{{end}}</table></section>{{else}}<p>No current endpoint report.</p>{{end}}{{end}}{{with .GapDispositions}}<h2>Evidence gap review decisions</h2><p>{{.Status}} · Revision {{.Revision}} · Opportunities {{.Total}} · Current decisions {{.Current}} · Pending decisions {{.Pending}} · Omitted opportunities {{.Omitted}}</p><p>{{.Limitation}}</p><table><tr><th>Endpoint / Request</th><th>Target / Review kind</th><th>Evidence status</th><th>Decision / Status</th><th>Advisory review age</th></tr>{{range .Rows}}<tr><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}} · {{.Review.Kind}}</td><td>{{.Review.Status}}</td><td>{{.Status}}{{with .Current}} · {{.Decision}} · {{.At}}{{end}}</td><td>{{.Age.Status}} · {{.Age.Basis}} · {{.Age.Since}} · Review after {{.Age.ReviewAfterHours}}h{{if .Age.Due}} · Review due{{end}}</td></tr>{{else}}<tr><td colspan="5">No review opportunities.</td></tr>{{end}}</table><h3>Noncurrent decisions</h3><table><tr><th>Endpoint / Request</th><th>Target</th><th>Reported decision / Time</th></tr>{{range .Noncurrent}}<tr><td>{{.Device}} · {{.RequestRevision}}</td><td>{{.Kind}}</td><td>{{.Decision}} · {{.At}}</td></tr>{{else}}<tr><td colspan="3">No noncurrent decisions.</td></tr>{{end}}</table>{{end}}<p>Changes are accepted only through the authorized JSON API, with the expected revision and an eligible current cluster member for record_review.</p></html>`))

func (a *app) fleetWorkspacePage(w http.ResponseWriter,r *http.Request){
	if out,ok:=a.readFleetWorkspace(w,r);ok{w.Header().Set("Content-Type","text/html; charset=utf-8");_ = fleetWorkspaceTemplate.Execute(w,out)}
}
