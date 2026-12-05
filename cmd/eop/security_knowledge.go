package main

import (
	"net/http"
	"sort"
	"time"
)

// Retained aggregate observation at the end of a reassessment cycle.
// This is never a verified remediation result or a causal success score.
type SecurityActionOutcome struct {
	At time.Time `json:"at"`
	ActionRevision int `json:"action_revision"`
	Disposition string `json:"disposition"`
	Status string `json:"status"`
	Baseline int `json:"baseline_matching_devices"`
	Reassessed int `json:"reassessed_devices"`
	StillMatches int `json:"still_matching_devices"`
	NoExactMatch int `json:"no_exact_match_devices"`
	Unavailable int `json:"unavailable_devices"`
	AwaitingFresh int `json:"awaiting_post_action_inventory"`
	Verified bool `json:"verified_remediation"`
}

func captureSecurityActionOutcome(s State,v SecurityIncident,now time.Time) *SecurityActionOutcome {
	w:=v.WorkflowState()
	r:=makeSecurityReassessment(s,v,now)
	return &SecurityActionOutcome{At:now.UTC(),ActionRevision:w.Revision,Disposition:w.Disposition,Status:r.Status,Baseline:r.Cohort,Reassessed:r.Reassessed,StillMatches:r.StillMatches,NoExactMatch:r.NoExactMatch,Unavailable:r.Unavailable,AwaitingFresh:r.AwaitingFresh}
}

type SecurityKnowledgeReference struct {
	Kind string `json:"kind"`
	URL string `json:"url"`
}

type SecurityRecommendation struct {
	Code string `json:"code"`
	Reason string `json:"reason"`
	Instruction string `json:"instruction"`
}

type SecurityKnowledgeReport struct {
	AsOf time.Time `json:"as_of"`
	IncidentID string `json:"incident_id"`
	CVE string `json:"cve_id"`
	Source string `json:"catalog_source"`
	Stage string `json:"workflow_stage"`
	MappingStatus string `json:"mapping_status"`
	RiskStatus string `json:"risk_metadata_status"`
	References []SecurityKnowledgeReference `json:"operator_asserted_references"`
	PreviousAttempts []SecurityActionOutcome `json:"retained_action_outcomes"`
	Current SecurityReassessmentReport `json:"current_reassessment"`
	Recommendations []SecurityRecommendation `json:"recommendations"`
	Limitation string `json:"limitation"`
}

func makeSecurityKnowledge(s State,v SecurityIncident,now time.Time) SecurityKnowledgeReport {
	w:=v.WorkflowState()
	r:=SecurityKnowledgeReport{AsOf:now,IncidentID:v.ID,CVE:v.CVE,Source:v.Source,Stage:w.Stage,MappingStatus:advisoryMappingState(s,v.Source,now),RiskStatus:advisoryRiskState(s,v.Source,now),References:[]SecurityKnowledgeReference{},PreviousAttempts:[]SecurityActionOutcome{},Current:makeSecurityReassessment(s,v,now),Recommendations:[]SecurityRecommendation{},Limitation:"Deterministic review guidance, not an AI model, verified vendor instruction, patch prescription or success prediction. References are current operator assertions and are never fetched. History is same incident only; outcomes are historical, unverified observations, not causal results. No automatic execution or closure."}
	add:=func(code,reason,instruction string) { r.Recommendations=append(r.Recommendations,SecurityRecommendation{code,reason,instruction}) }
	seen:=map[SecurityKnowledgeReference]bool{}
	ref:=func(kind,url string) {
		x:=SecurityKnowledgeReference{kind,url}
		if validAdvisoryReference(url) && !seen[x] { seen[x]=true;r.References=append(r.References,x) }
	}
	if c,ok:=s.AdvisoryCatalogs[v.Source];ok && advisoryCatalogReady(c,v.Source,now) {
		for _,a:=range c.Advisories {
			if a.CVE==v.CVE && a.Status=="published" { ref("catalog_assertion",a.Reference) }
		}
	}
	if r.MappingStatus=="ready" {
		for _,m:=range s.AdvisoryMappings[v.Source].Mappings {
			if m.CVE==v.CVE { ref("mapping_review_assertion",m.EvidenceURL) }
		}
	}
	if r.RiskStatus=="ready" {
		found:=false
		for _,m:=range s.AdvisoryRisk[v.Source].Records {
			if m.CVE==v.CVE { found=true;ref("risk_review_assertion",m.EvidenceURL) }
		}
		if !found { r.RiskStatus="record_missing" }
	}
	sort.Slice(r.References,func(i,j int)bool {
		a,b:=r.References[i],r.References[j]
		if a.Kind!=b.Kind { return a.Kind<b.Kind };return a.URL<b.URL
	})
	// Do not infer success from a disposition alone or from legacy events.
	for i,e:=range w.History {
		if i>=securityWorkflowLimit { break }
		if e.Action!="resume_investigation" || e.Outcome==nil || i==0 { continue }
		p:=w.History[i-1]
		o:=*e.Outcome
		if p.Action!="record_action" || o.ActionRevision!=p.Revision || o.Disposition!=p.Disposition || !o.At.Equal(e.At) || o.At.After(now) || o.Verified { continue }
		r.PreviousAttempts=append(r.PreviousAttempts,o)
	}
	if _,ok:=securityReassessmentRules(s,v,now);!ok {
		add("review_mapping","Current exact CVE rules are unavailable or invalid.","Review authorized advisory and affected-version evidence; restore a current reviewed mapping before comparison.")
	}
	if r.RiskStatus!="ready" {
		add("review_risk_metadata","Current reviewed severity or exploitation metadata is unavailable.","Review authoritative severity and exploitation information; do not infer absence of exploitation.")
	}
	switch w.Stage {
	case "unacknowledged": add("acknowledge","No acknowledgement is recorded.","Acknowledge the incident and review its source and evidence.")
	case "acknowledged": add("assign","No active investigation assignment is recorded.","Assign the authorized review team.")
	case "assigned": add("start_investigation","Assignment is recorded.","Begin the investigation and review applicability.")
	case "investigating":
		add("validate_applicability","Investigation is active.","Validate product identity, exact affected versions and asset context against authoritative vendor guidance.")
		add("approved_change_review","No verified remediation is established.","Evaluate vendor-recommended options through approved change control; record only actions actually attempted.")
	case "awaiting_reassessment":
		switch r.Current.Status {
		case "potential_match_persists":
			add("resume_investigation","At least one baseline device still has an exact potential match.","Recheck applicability and the reported action with the assigned team; investigate persistent matches.")
		case "cohort_no_exact_match_unverified":
			add("independent_verification","All captured cohort members no longer match the retained exact rules.","Verify actual patch or mitigation independently and check for uncovered or newly matching devices. Do not close on this observation alone.")
		case "inconclusive_coverage":
			add("collect_fresh_inventory","Not every captured device has eligible post-action evidence.","Obtain fresh complete inventory from missing or pending cohort members using approved collection.")
		default:
			add("reestablish_evidence","The recorded baseline or current rules cannot support comparison.","Review evidence gaps and resume investigation if a new baseline is required.")
		}
	}
	if len(r.PreviousAttempts)>0 {
		add("review_prior_attempts","Earlier action cycles have retained unverified observations.","Review earlier dispositions and evidence gaps before repeating an action; historical observations do not establish effectiveness.")
	}
	add("keep_incident_open","No independent verification is provided by this report.","Keep the incident open for authorized review.")
	return r
}

func (a *app) getSecurityKnowledge(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	for _,v:=range a.s.s.SecurityIncidents {
		if v.ID==r.PathValue("id") {
			out:=makeSecurityKnowledge(a.s.s,v,time.Now().UTC())
			a.s.mu.Unlock()
			jsonOut(w,200,out);return
		}
	}
	a.s.mu.Unlock()
	fail(w,404,"security incident not found")
}
