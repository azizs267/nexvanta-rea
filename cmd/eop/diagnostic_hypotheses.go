package main

import (
	"net/http"
	"sort"
	"time"
	"eop.local/s1lab/internal/restartknowledge"
)

type UnifiedDiagnosticHypothesis struct {
	Code string `json:"code"`
	SourceClass string `json:"source_class"`
	ReviewPriority string `json:"review_priority"`
	EvidenceStrength string `json:"evidence_strength"`
	Supporting []int `json:"supporting_finding_indices"`
	CounterEvidence []int `json:"counterevidence_finding_indices"`
	Limitations []string `json:"limitations"`
	MissingEvidence []string `json:"missing_evidence"`
	NextCheck string `json:"next_check"`
}

type DiagnosticHypothesisReport struct {
	ContextHypotheses *restartknowledge.ContextHypotheses `json:"context_hypotheses,omitempty"`
	AsOf time.Time `json:"as_of"`
	DeviceID string `json:"device_id"`
	Status string `json:"status"`
	RootCause string `json:"root_cause"`
	Coverage []UnifiedDiagnosticCoverage `json:"coverage"`
	Findings []UnifiedDiagnosticFinding `json:"findings"`
	Hypotheses []UnifiedDiagnosticHypothesis `json:"hypotheses"`
	Limitation string `json:"limitation"`
}

// The ordering prioritizes investigation, not a probability of causation.
// Finding indices are zero-based and refer only to this report.
func diagnosticHypothesesFromReport(u UnifiedDiagnosticReport) DiagnosticHypothesisReport {
	r:=DiagnosticHypothesisReport{AsOf:u.AsOf,DeviceID:u.DeviceID,Status:"no_supported_review_hypothesis",RootCause:"unknown",Coverage:u.Coverage,Findings:u.Findings,Hypotheses:[]UnifiedDiagnosticHypothesis{},Limitation:"Deterministic investigation candidates, not diagnoses, calibrated confidence, likelihood of cause or verified health. Evidence strength describes marker versus contextual support only. Counterevidence limits a specific interpretation, not every possible cause. Sources are separate client assertions; findings are bounded observations, not independent failures. No LLM or automated remediation."}
	if u.Status=="device_disabled" || u.Status=="evidence_unavailable" { r.Status=u.Status;return r }
	for _,source:=range []string{"native","synthetic"} {
		indices:=func(codes ...string) []int {
			out:=[]int{}
			for i,f:=range u.Findings {
				if f.SourceClass!=source { continue }
				for _,code:=range codes { if f.Code==code { out=append(out,i);break } }
			}
			return out
		}
		add:=func(code,priority,strength string,support,counter []int,limits,missing []string,next string) {
			if len(support)==0 { return }
			r.Hypotheses=append(r.Hypotheses,UnifiedDiagnosticHypothesis{Code:code,SourceClass:source,ReviewPriority:priority,EvidenceStrength:strength,Supporting:support,CounterEvidence:counter,Limitations:limits,MissingEvidence:missing,NextCheck:next})
		}
		none:=[]int{}
		bug:=indices("bugcheck_markers")
		unclean:=indices("repeated_unexpected_boot_candidates","repeated_unclean_markers_unresolved","unclean_restart_markers")
		crash:=indices("repeated_application_signature")
		add("os_bugcheck_investigation","first_review","direct_marker",bug,none,[]string{"Bugcheck markers support an OS crash investigation, not identification of the failing driver or hardware."},[]string{"Authorized dump analysis","Bugcheck parameters and stack evidence"},"Compare bugcheck signatures and inspect authorized dump metadata.")
		add("unclean_shutdown_power_or_reset_review","first_review","nonspecific_marker",unclean,bug,[]string{"An unclean marker cannot distinguish loss of power, forced reset, system crash or other interruption.","Bugcheck evidence, if present, is an alternative explanation in the same snapshot, not necessarily the same boot."},[]string{"Power and thermal telemetry","UPS or hardware logs","Failure onset and boot-session confirmation"},"Check boot boundaries and independent power, reset and thermal evidence.")
		add("application_fault_review","first_review","direct_marker",crash,none,[]string{"Repeated application signatures are record patterns, not necessarily independent crashes or compatibility failures."},[]string{"Application and module build identity","Authorized crash dump and reproduction evidence"},"Review repeated fault signatures and reproduce with an approved test.")
		prior:=indices("resource_pressure_before_boot_observation")
		latest:=indices("current_resource_pressure")
		add("resource_pressure_review","context_review","temporal_context",prior,none,[]string{"A high reading before a boot observation may be after failure onset; volume occupancy is not I/O latency."},[]string{"Continuous pre-failure utilization","Process attribution and memory pressure evidence"},"Review sustained resource trends and actual failure onset.")
		add("current_capacity_review","context_review","snapshot_context",latest,none,[]string{"A single high sample is not sustained resource exhaustion or a failure prediction."},[]string{"Repeated samples and workload context"},"Collect additional resource samples and evaluate workload.")
		updates:=indices("prior_update_marker_association")
		counter:=[]int{}
		for _,i:=range updates { if len(u.Findings[i].EarlierApplicationRecords)>0 { counter=append(counter,i) } }
		add("update_regression_review","context_review","temporal_context",updates,counter,[]string{"A preceding update marker does not establish update identity or causality.","Earlier matching application records weaken a claim that this update introduced that signature."},[]string{"Verified installed update identity","Failure onset","Unaffected comparison endpoints"},"Verify actual update history and compare pre-update failures.")
		drivers:=indices("driver_registration_difference")
		if len(drivers)>0 && len(bug)+len(unclean)>0 {
			add("driver_regression_review","context_review","snapshot_context",append(append(append([]int{},drivers...),bug...),unclean...),none,[]string{"Driver registration differences and failure markers coexist in this source; installation time and causal relationship are unknown."},[]string{"Driver identity and install timeline","Dump stack evidence","Known-good comparison"},"Compare driver history with independently verified crash evidence.")
		}
		software:=indices("software_registration_difference")
		if len(software)>0 && len(crash)>0 {
			add("application_compatibility_review","context_review","snapshot_context",append(append([]int{},software...),crash...),none,[]string{"Software registration differences do not establish a change to the faulting application or a compatibility problem."},[]string{"Exact application version and dependency changes","Controlled reproduction"},"Review approved software changes and application dependencies.")
		}
	}
	sort.SliceStable(r.Hypotheses,func(i,j int)bool {
		a,b:=r.Hypotheses[i],r.Hypotheses[j]
		if a.SourceClass!=b.SourceClass { return a.SourceClass<b.SourceClass }
		if a.ReviewPriority!=b.ReviewPriority { return a.ReviewPriority=="first_review" }
		return false
	})
	r.ContextHypotheses=makeContextHypotheses(u)
	if len(r.Hypotheses)>0 || (r.ContextHypotheses!=nil&&r.ContextHypotheses.Total>0) { r.Status="review_hypotheses_available" }
	return r
}

func (a *app) getDiagnosticHypotheses(w http.ResponseWriter,r *http.Request) {
	if u,ok:=a.readUnifiedDiagnostics(w,r);ok { jsonOut(w,200,diagnosticHypothesesFromReport(u)) }
}
