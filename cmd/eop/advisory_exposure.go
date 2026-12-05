package main

import (
	"html/template"
	"net/http"
	"sort"
	"time"
)

type ExposureCoverage struct {
	Registered int `json:"registered_devices"`
	Disabled int `json:"disabled_devices"`
	Enabled int `json:"enabled_devices"`
	Missing int `json:"inventory_missing"`
	Invalid int `json:"inventory_invalid"`
	Stale int `json:"inventory_stale_or_future"`
	Incomplete int `json:"inventory_incomplete"`
	Eligible int `json:"inventory_eligible"`
}

type ExposureGroup struct {
	ID string `json:"id"`
	MatchingDevices int `json:"devices_with_potential_match"`
}

type ExposureSourceReport struct {
	Source string `json:"catalog_source"`
	Status string `json:"mapping_status"`
	CatalogRevision int `json:"catalog_revision,omitempty"`
	MappingRevision int `json:"mapping_revision,omitempty"`
	ReviewedRules int `json:"active_reviewed_rules"`
	Eligible int `json:"eligible_inventory_devices"`
	Assessed int `json:"assessed_against_rules"`
	Unassessed int `json:"eligible_but_unassessed"`
	MatchingDevices int `json:"devices_with_potential_match"`
	NoMatch int `json:"devices_without_exact_rule_match"`
	CVEs []ExposureGroup `json:"cve_groups"`
	Products []ExposureGroup `json:"reviewed_product_groups"`
}

type AdvisoryExposureReport struct {
	AsOf time.Time `json:"as_of"`
	Status string `json:"status"`
	Coverage ExposureCoverage `json:"coverage"`
	Sources []ExposureSourceReport `json:"sources"`
	Limitation string `json:"limitation"`
}

type exposureIndex struct {
	rules map[SoftwareTuple][]AdvisoryMapping
	cves map[string]int
	products map[string]int
}

// Build each source index once, not once per endpoint. Rule readiness is
// inherited from the per-device matching engine; an empty set is unassessed.
func prepareExposure(s State, source string, now time.Time) (ExposureSourceReport, exposureIndex) {
	r:=ExposureSourceReport{Source:source,Status:advisoryMappingState(s,source,now),CVEs:[]ExposureGroup{},Products:[]ExposureGroup{}}
	idx:=exposureIndex{rules:map[SoftwareTuple][]AdvisoryMapping{},cves:map[string]int{},products:map[string]int{}}
	if r.Status!="ready" { return r,idx }
	c,m:=s.AdvisoryCatalogs[source],s.AdvisoryMappings[source]
	r.CatalogRevision=c.Revision
	r.MappingRevision=m.Revision
	r.ReviewedRules=len(m.Mappings)
	if len(m.Mappings)==0 {
		r.Status="no_active_reviewed_rules"
		return r,idx
	}
	for _,v:=range m.Mappings {
		idx.rules[v.Software]=append(idx.rules[v.Software],v)
		idx.cves[v.CVE]=0
		idx.products[v.ProductID]=0
	}
	return r,idx
}

func exposureInventoryState(id string,d Device,now time.Time) string {
	if d.ID!=id { return "invalid" }
	p:=d.Software
	if p==nil { return "missing" }
	if !validStoredSoftware(p,id) { return "invalid" }
	v:=p.Snapshot
	if !cohortFresh(v.CollectedAt,p.ReceivedAt,now,softwareFresh) { return "stale" }
	if !v.Complete { return "incomplete" }
	return "eligible"
}

func exposureGroups(m map[string]int) []ExposureGroup {
	out:=make([]ExposureGroup,0,len(m))
	for id,n:=range m { out=append(out,ExposureGroup{ID:id,MatchingDevices:n}) }
	sort.Slice(out,func(i,j int)bool {
		if out[i].MatchingDevices!=out[j].MatchingDevices { return out[i].MatchingDevices>out[j].MatchingDevices }
		return out[i].ID<out[j].ID
	})
	return out
}

// All rows are bounded by the existing source-specific rule cap. Count devices
// independently per group; group totals may overlap and must not be summed.
func makeAdvisoryExposure(s State,now time.Time) AdvisoryExposureReport {
	r:=AdvisoryExposureReport{AsOf:now,Status:"not_assessed",Coverage:ExposureCoverage{Registered:len(s.Devices)},Sources:[]ExposureSourceReport{},Limitation:"Potential exact registration-to-reviewed-rule associations only, not confirmed vulnerabilities, actual exposure, exploitability, patch state or safety. Native-reported inventory uses operator-curated rules; synthetic uses fixture rules only. Counts are distinct devices within each group; groups overlap. Assessed means evaluated against this nonempty bounded rule set, not comprehensive vulnerability assessment. A zero match or missing, stale, incomplete or invalid inventory does not establish safety. Group counts do not represent all installations of a product or true affected populations. Source labels and mappings are assertions; no live feed, severity ranking, notification or remediation."}
	if len(s.Devices)>fleetMaxDevices {
		r.Status="scan_limit_exceeded"
		return r
	}
	curated,ci:=prepareExposure(s,advisoryCurated,now)
	synthetic,si:=prepareExposure(s,sourceFixture,now)
	for id,d:=range s.Devices {
		if d.Disabled { r.Coverage.Disabled++;continue }
		r.Coverage.Enabled++
		switch exposureInventoryState(id,d,now) {
		case "missing": r.Coverage.Missing++;continue
		case "invalid": r.Coverage.Invalid++;continue
		case "stale": r.Coverage.Stale++;continue
		case "incomplete": r.Coverage.Incomplete++;continue
		}
		r.Coverage.Eligible++
		row,idx:=&curated,&ci
		if d.Software.Snapshot.Source==sourceFixture { row,idx=&synthetic,&si }
		row.Eligible++
		if row.Status!="ready" {
			row.Unassessed++
			continue
		}
		row.Assessed++
		cves,products:=map[string]bool{},map[string]bool{}
		for _,t:=range d.Software.Snapshot.Software {
			for _,v:=range idx.rules[t] {
				cves[v.CVE]=true
				products[v.ProductID]=true
			}
		}
		if len(cves)==0 { row.NoMatch++ } else { row.MatchingDevices++ }
		for id:=range cves { idx.cves[id]++ }
		for id:=range products { idx.products[id]++ }
	}
	curated.CVEs=exposureGroups(ci.cves)
	curated.Products=exposureGroups(ci.products)
	synthetic.CVEs=exposureGroups(si.cves)
	synthetic.Products=exposureGroups(si.products)
	r.Sources=append(r.Sources,curated,synthetic)
	assessed:=curated.Assessed+synthetic.Assessed
	if assessed>0 {
		r.Status="partial_rule_assessment"
		if assessed==r.Coverage.Enabled { r.Status="enabled_devices_rule_assessed" }
	}
	return r
}

func (a *app) readAdvisoryExposure(w http.ResponseWriter,r *http.Request)(AdvisoryExposureReport,bool) {
	if !a.admin(w,r) { return AdvisoryExposureReport{},false }
	a.s.mu.Lock()
	out:=makeAdvisoryExposure(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}

func (a *app) getAdvisoryExposure(w http.ResponseWriter,r *http.Request) {
	if v,ok:=a.readAdvisoryExposure(w,r);ok { jsonOut(w,200,v) }
}

var advisoryExposureTemplate=template.Must(template.New("advisory-exposure").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Potential advisory associations</title><style>body{font:16px system-ui;max-width:1100px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%;margin:1rem 0}td,th{padding:.5rem;text-align:left;border-bottom:1px solid #ddd;overflow-wrap:anywhere}th{background:#e8edf4}p{line-height:1.5}</style><a href="/lab/management-report">Operational summary</a> · <a href="/lab/advisory-exposure">JSON</a><h1>Potential advisory associations</h1><p>{{.AsOf}} · {{.Status}}</p><p>{{.Limitation}}</p><h2>Inventory coverage</h2>{{if eq .Status "scan_limit_exceeded"}}<p>Registered devices: {{.Coverage.Registered}}. Assessment skipped: device scan guard exceeded.</p>{{else}}<p>Registered {{.Coverage.Registered}} · Enabled {{.Coverage.Enabled}} · Disabled {{.Coverage.Disabled}} · Eligible {{.Coverage.Eligible}}</p><p>Missing {{.Coverage.Missing}} · Invalid {{.Coverage.Invalid}} · Stale/future {{.Coverage.Stale}} · Incomplete {{.Coverage.Incomplete}}</p>{{range .Sources}}<h2>{{.Source}}</h2><p>Mapping status {{.Status}} · Catalog revision {{.CatalogRevision}} · Mapping revision {{.MappingRevision}} · Active rules {{.ReviewedRules}}</p><p>Eligible {{.Eligible}} · Assessed against rules {{.Assessed}} · Eligible but unassessed {{.Unassessed}} · Devices with potential matches {{.MatchingDevices}} · No exact rule match {{.NoMatch}}</p><h3>CVE groups</h3><table><tr><th>CVE identifier</th><th>Distinct matching devices</th></tr>{{range .CVEs}}<tr><td>{{.ID}}</td><td>{{.MatchingDevices}}</td></tr>{{else}}<tr><td colspan="2">No active groups.</td></tr>{{end}}</table><h3>Reviewed product groups</h3><table><tr><th>Local reviewed product ID</th><th>Distinct matching devices</th></tr>{{range .Products}}<tr><td>{{.ID}}</td><td>{{.MatchingDevices}}</td></tr>{{else}}<tr><td colspan="2">No active groups.</td></tr>{{end}}</table>{{end}}{{end}}<p><a href="/lab/advisory-mappings">Authorized mapping records</a> · <a href="/lab/advisories">Authorized advisory catalog</a></p></html>`))

func (a *app) advisoryExposurePage(w http.ResponseWriter,r *http.Request) {
	if v,ok:=a.readAdvisoryExposure(w,r);ok {
		w.Header().Set("Content-Type","text/html; charset=utf-8")
		_ = advisoryExposureTemplate.Execute(w,v)
	}
}
