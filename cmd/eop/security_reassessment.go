package main

import (
	"net/http"
	"sort"
	"time"
)

const securityReassessmentLimit = 256

type SecurityReassessmentBaseline struct {
	Status string `json:"status"`
	At time.Time `json:"at"`
	WorkflowRevision int `json:"workflow_revision"`
	CatalogRevision int `json:"catalog_revision,omitempty"`
	MappingRevision int `json:"mapping_revision,omitempty"`
	CatalogSHA256 string `json:"catalog_sha256,omitempty"`
	MatchingDevices int `json:"matching_devices"`
	DeviceIDs []string `json:"device_ids,omitempty"`
}

func securityInventorySource(source string) string {
	switch source {
	case sourceFixture: return sourceFixture
	case advisoryCurated: return softwareWindows
	default: return ""
	}
}

func securityReassessmentRules(s State,v SecurityIncident,now time.Time) (map[SoftwareTuple]bool,bool) {
	if securityInventorySource(v.Source)=="" || advisoryMappingState(s,v.Source,now)!="ready" { return nil,false }
	rules:=map[SoftwareTuple]bool{}
	for _,m:=range s.AdvisoryMappings[v.Source].Mappings {
		if m.CVE==v.CVE { rules[m.Software]=true }
	}
	return rules,len(rules)>0
}

func securityTupleMatch(p *StoredSoftware,rules map[SoftwareTuple]bool) bool {
	for _,tuple:=range p.Snapshot.Software { if rules[tuple] { return true } }
	return false
}

// Capture only the currently observable positive cohort at action recording.
// Earlier incident counts cannot reconstruct historical device membership.
func captureSecurityReassessment(s State,v SecurityIncident,revision int,now time.Time) *SecurityReassessmentBaseline {
	b:=&SecurityReassessmentBaseline{At:now.UTC(),WorkflowRevision:revision,Status:"rules_unavailable"}
	if len(s.Devices)>fleetMaxDevices { b.Status="scan_limit_exceeded";return b }
	rules,ok:=securityReassessmentRules(s,v,now)
	if !ok { return b }
	c,m:=s.AdvisoryCatalogs[v.Source],s.AdvisoryMappings[v.Source]
	b.CatalogRevision,b.MappingRevision,b.CatalogSHA256=c.Revision,m.Revision,c.NormalizedSHA256
	for id,d:=range s.Devices {
		if d.Disabled || !uuidRE.MatchString(id) || exposureInventoryState(id,d,now)!="eligible" || d.Software.Snapshot.Source!=securityInventorySource(v.Source) { continue }
		if !securityTupleMatch(d.Software,rules) { continue }
		b.MatchingDevices++
		if len(b.DeviceIDs)<securityReassessmentLimit { b.DeviceIDs=append(b.DeviceIDs,id) }
	}
	switch {
	case b.MatchingDevices>securityReassessmentLimit:
		b.Status="cohort_limit_exceeded";b.DeviceIDs=nil
	case b.MatchingDevices==0:
		b.Status="no_positive_baseline"
	default:
		b.Status="captured";sort.Strings(b.DeviceIDs)
	}
	return b
}

type SecurityReassessmentReport struct {
	AsOf time.Time `json:"as_of"`
	IncidentID string `json:"incident_id"`
	CVE string `json:"cve_id"`
	Source string `json:"catalog_source"`
	Status string `json:"status"`
	BaselineStatus string `json:"baseline_status,omitempty"`
	BaselineAt *time.Time `json:"baseline_at,omitempty"`
	Cohort int `json:"baseline_matching_devices"`
	Reassessed int `json:"reassessed_devices"`
	StillMatches int `json:"still_matching_devices"`
	NoExactMatch int `json:"no_exact_match_devices"`
	Unavailable int `json:"unavailable_devices"`
	AwaitingFresh int `json:"awaiting_post_action_inventory"`
	Verified bool `json:"verified_remediation"`
	Limitation string `json:"limitation"`
}

func makeSecurityReassessment(s State,v SecurityIncident,now time.Time) SecurityReassessmentReport {
	r:=SecurityReassessmentReport{AsOf:now,IncidentID:v.ID,CVE:v.CVE,Source:v.Source,Status:"not_awaiting_reassessment",Limitation:"Only currently matching devices captured when the operator recorded an action; not all historical or affected devices. Requires fresh complete same-source inventory collected and received strictly after recording, and unchanged current catalog and mapping revision. No exact match does not prove a patch, mitigation, safety or resolution. Incident remains open."}
	w:=v.WorkflowState()
	if w.Stage!="awaiting_reassessment" { return r }
	r.Status="baseline_unavailable"
	b:=w.Reassessment
	if b==nil { return r }
	r.BaselineStatus,r.BaselineAt,r.Cohort=b.Status,&b.At,b.MatchingDevices
	if b.Status!="captured" { return r }
	r.Unavailable=r.Cohort
	if b.WorkflowRevision!=w.Revision || b.At.IsZero() || b.At.After(now) || b.MatchingDevices<=0 || b.MatchingDevices>securityReassessmentLimit || len(b.DeviceIDs)!=b.MatchingDevices || len(w.History)==0 { r.Status="invalid_baseline";return r }
	last:=w.History[len(w.History)-1]
	if last.Action!="record_action" || last.Revision!=b.WorkflowRevision || !last.At.Equal(b.At) { r.Status="invalid_baseline";return r }
	seen:=map[string]bool{}
	for _,id:=range b.DeviceIDs {
		if !uuidRE.MatchString(id) || seen[id] { r.Status="invalid_baseline";return r }
		seen[id]=true
	}
	if len(s.Devices)>fleetMaxDevices { r.Status="scan_limit_exceeded";return r }
	rules,ok:=securityReassessmentRules(s,v,now)
	if !ok { r.Status="rules_unavailable";return r }
	c,m:=s.AdvisoryCatalogs[v.Source],s.AdvisoryMappings[v.Source]
	if c.Revision!=b.CatalogRevision || m.Revision!=b.MappingRevision || c.NormalizedSHA256!=b.CatalogSHA256 { r.Status="rule_revision_changed";return r }
	r.Unavailable=0
	for _,id:=range b.DeviceIDs {
		d,ok:=s.Devices[id]
		if !ok || d.Disabled || exposureInventoryState(id,d,now)!="eligible" || d.Software.Snapshot.Source!=securityInventorySource(v.Source) { r.Unavailable++;continue }
		p:=d.Software
		if !p.Snapshot.CollectedAt.After(b.At) || !p.ReceivedAt.After(b.At) { r.AwaitingFresh++;continue }
		r.Reassessed++
		if securityTupleMatch(p,rules) { r.StillMatches++ } else { r.NoExactMatch++ }
	}
	switch {
	case r.StillMatches>0: r.Status="potential_match_persists"
	case r.Reassessed!=r.Cohort: r.Status="inconclusive_coverage"
	default: r.Status="cohort_no_exact_match_unverified"
	}
	return r
}

func (a *app) getSecurityReassessment(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	for _,v:=range a.s.s.SecurityIncidents {
		if v.ID==r.PathValue("id") { jsonOut(w,200,makeSecurityReassessment(a.s.s,v,time.Now().UTC()));return }
	}
	fail(w,404,"security incident not found")
}
