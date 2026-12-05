package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"time"
)

type AdvisoryRiskRecord struct {
	CVE string `json:"cve_id"`
	CVSSVersion string `json:"reported_cvss_version"`
	ScoreTenths int `json:"reported_base_score_tenths"`
	Exploitation string `json:"reported_exploitation"`
	EvidenceURL string `json:"evidence_url"`
}

func (v *AdvisoryRiskRecord) UnmarshalJSON(b []byte) error {
	d:=json.NewDecoder(bytes.NewReader(b))
	x,e:=d.Token()
	if e!=nil || x!=json.Delim('{') { return errors.New("risk object required") }
	var out AdvisoryRiskRecord
	seen:=map[string]bool{}
	for d.More() {
		k,e:=d.Token()
		name,ok:=k.(string)
		if e!=nil || !ok || seen[name] { return errors.New("invalid risk field") }
		seen[name]=true
		var raw json.RawMessage
		if d.Decode(&raw)!=nil || bytes.Equal(bytes.TrimSpace(raw),[]byte("null")) { return errors.New("invalid risk value") }
		var dst any
		switch name {
		case "cve_id": dst=&out.CVE
		case "reported_cvss_version": dst=&out.CVSSVersion
		case "reported_base_score_tenths": dst=&out.ScoreTenths
		case "reported_exploitation": dst=&out.Exploitation
		case "evidence_url": dst=&out.EvidenceURL
		default: return errors.New("unknown risk field")
		}
		if json.Unmarshal(raw,dst)!=nil { return errors.New("invalid risk value") }
	}
	if x,e:=d.Token();e!=nil || x!=json.Delim('}') || len(seen)!=5 || d.Decode(new(any))!=io.EOF { return errors.New("incomplete risk record") }
	*v=out
	return nil
}

type AdvisoryRiskImport struct {
	ExpectedRevision int `json:"expected_revision"`
	Source string `json:"source"`
	CatalogRevision int `json:"catalog_revision"`
	Records []AdvisoryRiskRecord `json:"records"`
}

type AdvisoryRiskSet struct {
	Revision int `json:"revision"`
	Source string `json:"source"`
	CatalogRevision int `json:"catalog_revision"`
	CatalogSHA256 string `json:"catalog_sha256"`
	ReviewedAt time.Time `json:"reviewed_at"`
	Actor string `json:"actor"`
	Records []AdvisoryRiskRecord `json:"records"`
}

func validAdvisoryRiskRecords(records []AdvisoryRiskRecord,c AdvisoryCatalog) bool {
	if records==nil || len(records)>advisoryLimit { return false }
	published,seen:=map[string]bool{},map[string]bool{}
	for _,v:=range c.Advisories { if v.Status=="published" { published[v.CVE]=true } }
	for _,v:=range records {
		validScore:=(v.CVSSVersion=="unknown" && v.ScoreTenths == -1) || ((v.CVSSVersion=="3.1" || v.CVSSVersion=="4.0") && v.ScoreTenths>=0 && v.ScoreTenths<=100)
		if !validScore || (v.Exploitation!="reported" && v.Exploitation!="unknown") || !published[v.CVE] || seen[v.CVE] || !validAdvisoryReference(v.EvidenceURL) { return false }
		seen[v.CVE]=true
	}
	return true
}

func applyAdvisoryRisk(s State,in AdvisoryRiskImport,now time.Time)(State,int) {
	if !validAdvisorySource(in.Source) || in.ExpectedRevision<0 || in.CatalogRevision<=0 || in.Records==nil || len(in.Records)>advisoryLimit { return s,422 }
	c,ok:=s.AdvisoryCatalogs[in.Source]
	old:=s.AdvisoryRisk[in.Source]
	if !ok || !advisoryCatalogReady(c,in.Source,now) || in.CatalogRevision!=c.Revision || in.ExpectedRevision!=old.Revision || now.Before(old.ReviewedAt) || old.Revision==int(^uint(0)>>1) { return s,409 }
	if !validAdvisoryRiskRecords(in.Records,c) { return s,422 }
	records:=append([]AdvisoryRiskRecord{},in.Records...)
	sort.Slice(records,func(i,j int)bool{return records[i].CVE<records[j].CVE})
	n:=s
	n.AdvisoryRisk=make(map[string]AdvisoryRiskSet,len(s.AdvisoryRisk)+1)
	for k,v:=range s.AdvisoryRisk { n.AdvisoryRisk[k]=v }
	n.AdvisoryRisk[in.Source]=AdvisoryRiskSet{Revision:old.Revision+1,Source:in.Source,CatalogRevision:c.Revision,CatalogSHA256:c.NormalizedSHA256,ReviewedAt:now.UTC(),Actor:"lab-admin",Records:records}
	return n,200
}

func advisoryRiskState(s State,source string,now time.Time) string {
	c,ok:=s.AdvisoryCatalogs[source]
	if !ok || !advisoryCatalogReady(c,source,now) { return "catalog_unavailable" }
	v,ok:=s.AdvisoryRisk[source]
	if !ok { return "no_reviewed_risk_set" }
	if v.Source!=source || v.CatalogRevision!=c.Revision || v.CatalogSHA256!=c.NormalizedSHA256 { return "catalog_revision_changed" }
	if v.Revision<=0 || v.Actor!="lab-admin" || v.ReviewedAt.IsZero() || v.ReviewedAt.Before(c.ImportedAt) || v.ReviewedAt.After(now) || !validAdvisoryRiskRecords(v.Records,c) { return "invalid_risk_set" }
	return "ready"
}

type AdvisoryRiskView struct {
	AdvisoryRiskSet
	Status string `json:"status"`
}
type AdvisoryRiskReport struct {
	AsOf time.Time `json:"as_of"`
	Sets []AdvisoryRiskView `json:"sets"`
	Limitation string `json:"limitation"`
}
func makeAdvisoryRiskReport(s State,now time.Time) AdvisoryRiskReport {
	r:=AdvisoryRiskReport{AsOf:now,Sets:[]AdvisoryRiskView{},Limitation:"Operator-asserted base scores and exploitation reports, not independently verified CVSS calculations, vectors or exploitation intelligence. Score -1 means unknown, not zero. References are not fetched. Catalog refresh invalidates risk review."}
	for _,source:=range []string{advisoryCurated,sourceFixture} {
		if v,ok:=s.AdvisoryRisk[source];ok { r.Sets=append(r.Sets,AdvisoryRiskView{v,advisoryRiskState(s,source,now)}) }
	}
	return r
}

type SecurityPriority struct {
	CVE string `json:"cve_id"`
	MatchingDevices int `json:"devices_with_potential_match"`
	Queue string `json:"review_queue"`
	Reason string `json:"reason"`
	MetadataStatus string `json:"metadata_status"`
	CVSSVersion string `json:"reported_cvss_version"`
	ScoreTenths int `json:"reported_base_score_tenths"`
	Exploitation string `json:"reported_exploitation"`
}

type SecurityPrioritySource struct {
	Source string `json:"source"`
	MappingStatus string `json:"mapping_status"`
	RiskStatus string `json:"risk_metadata_status"`
	CatalogRevision int `json:"catalog_revision,omitempty"`
	MappingRevision int `json:"mapping_revision,omitempty"`
	RiskRevision int `json:"risk_revision,omitempty"`
	Assessed int `json:"assessed_against_rules"`
	EligibleUnassessed int `json:"eligible_but_unassessed"`
	Items []SecurityPriority `json:"priorities"`
}
type SecurityPriorityReport struct {
	AsOf time.Time `json:"as_of"`
	Status string `json:"status"`
	Coverage ExposureCoverage `json:"coverage"`
	Sources []SecurityPrioritySource `json:"sources"`
	Limitation string `json:"limitation"`
}

// Local triage policy, not a CVSS computation or calibrated risk model.
// Exploitation reports take precedence; missing severity gets an explicit
// evidence queue. Unknown exploitation never means no exploitation.
func classifySecurityPriority(p *SecurityPriority) {
	switch {
	case p.Exploitation=="reported":
		p.Queue,p.Reason="urgent_review","operator_reported_exploitation"
	case p.ScoreTenths>=90:
		p.Queue,p.Reason="urgent_review","reported_base_score_at_least_9"
	case p.ScoreTenths>=70:
		p.Queue,p.Reason="elevated_review","reported_base_score_at_least_7"
	case p.ScoreTenths<0:
		p.Queue,p.Reason="evidence_review","missing_or_unusable_severity"
	default:
		p.Queue,p.Reason="standard_review","reported_score_below_7_no_exploitation_report"
	}
}

func securityQueueOrder(s string) int {
	switch s {
	case "urgent_review": return 0
	case "elevated_review": return 1
	case "evidence_review": return 2
	default: return 3
	}
}

func makeSecurityPriorities(s State,now time.Time) SecurityPriorityReport {
	return securityPrioritiesFromExposure(s,makeAdvisoryExposure(s,now),now)
}

func securityPrioritiesFromExposure(s State,e AdvisoryExposureReport,now time.Time) SecurityPriorityReport {
	r:=SecurityPriorityReport{AsOf:now,Status:e.Status,Coverage:e.Coverage,Sources:[]SecurityPrioritySource{},Limitation:"Local review policy for positive potential matches only; not verified exposure, exploitability, CVSS calculation, calibrated risk or patch recommendation. Scores and exploitation reports are operator assertions. Unknown exploitation is not absence; unknown score is -1. Separate source queues, then distinct matching device count and lexical CVE order. No asset criticality, internet reachability, compensating controls or business impact assessment. Unassessed devices and zero matches are not safe. No automatic incident or remediation."}
	for _,src:=range e.Sources {
		row:=SecurityPrioritySource{Source:src.Source,MappingStatus:src.Status,RiskStatus:advisoryRiskState(s,src.Source,now),CatalogRevision:src.CatalogRevision,MappingRevision:src.MappingRevision,Assessed:src.Assessed,EligibleUnassessed:src.Unassessed,Items:[]SecurityPriority{}}
		metadata:=map[string]AdvisoryRiskRecord{}
		if row.RiskStatus=="ready" {
			v:=s.AdvisoryRisk[src.Source]
			row.RiskRevision=v.Revision
			for _,m:=range v.Records { metadata[m.CVE]=m }
		}
		for _,g:=range src.CVEs {
			if g.MatchingDevices<=0 { continue }
			p:=SecurityPriority{CVE:g.ID,MatchingDevices:g.MatchingDevices,MetadataStatus:row.RiskStatus,CVSSVersion:"unknown",ScoreTenths:-1,Exploitation:"unknown"}
			if row.RiskStatus=="ready" {
				p.MetadataStatus="record_missing"
				if v,ok:=metadata[g.ID];ok {
					p.MetadataStatus="reviewed_assertion"
					p.CVSSVersion,p.ScoreTenths,p.Exploitation=v.CVSSVersion,v.ScoreTenths,v.Exploitation
				}
			}
			classifySecurityPriority(&p)
			row.Items=append(row.Items,p)
		}
		sort.Slice(row.Items,func(i,j int)bool{
			a,b:=row.Items[i],row.Items[j]
			if securityQueueOrder(a.Queue)!=securityQueueOrder(b.Queue) { return securityQueueOrder(a.Queue)<securityQueueOrder(b.Queue) }
			if a.MatchingDevices!=b.MatchingDevices { return a.MatchingDevices>b.MatchingDevices }
			return a.CVE<b.CVE
		})
		r.Sources=append(r.Sources,row)
	}
	return r
}

func (a *app) importAdvisoryRisk(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	if r.Header.Get("Origin")!="" || r.Header.Get("Sec-Fetch-Site")!="" { fail(w,403,"browser mutation not supported");return }
	var in AdvisoryRiskImport
	if !decode(w,r,&in) { return }
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	now:=time.Now().UTC()
	n,status:=applyAdvisoryRisk(a.s.s,in,now)
	if status!=200 { fail(w,status,"invalid or conflicting risk metadata");return }
	if err:=evaluateSecurityIncidents(&n,now);err!=nil { fail(w,503,"security notification outbox unavailable");return }
	if a.s.save(n)!=nil { fail(w,503,"risk state unavailable");return }
	jsonOut(w,200,n.AdvisoryRisk[in.Source])
}
func (a *app) getAdvisoryRisk(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	out:=makeAdvisoryRiskReport(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w,200,out)
}
func (a *app) getSecurityPriorities(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	out:=makeSecurityPriorities(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w,200,out)
}
