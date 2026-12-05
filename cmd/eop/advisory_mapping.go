package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"time"
)

const advisoryMappingLimit = 50
var advisoryProductID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,79}$`)

type AdvisoryMapping struct {
	CVE string `json:"cve_id"`
	ProductID string `json:"reviewed_product_id"`
	Software SoftwareTuple `json:"software"`
	EvidenceURL string `json:"evidence_url"`
}

func (v *AdvisoryMapping) UnmarshalJSON(b []byte) error {
	d:=json.NewDecoder(bytes.NewReader(b))
	x,e:=d.Token()
	if e!=nil || x!=json.Delim('{') { return errors.New("mapping object required") }
	seen:=map[string]bool{}
	var out AdvisoryMapping
	for d.More() {
		k,e:=d.Token()
		name,ok:=k.(string)
		if e!=nil || !ok || seen[name] { return errors.New("invalid mapping field") }
		seen[name]=true
		var raw json.RawMessage
		if d.Decode(&raw)!=nil || bytes.Equal(bytes.TrimSpace(raw),[]byte("null")) { return errors.New("invalid mapping value") }
		var dst any
		switch name {
		case "cve_id": dst=&out.CVE
		case "reviewed_product_id": dst=&out.ProductID
		case "software": dst=&out.Software
		case "evidence_url": dst=&out.EvidenceURL
		default: return errors.New("unknown mapping field")
		}
		if json.Unmarshal(raw,dst)!=nil { return errors.New("invalid mapping value") }
	}
	if x,e:=d.Token();e!=nil || x!=json.Delim('}') || len(seen)!=4 || d.Decode(new(any))!=io.EOF { return errors.New("incomplete mapping") }
	*v=out
	return nil
}

type AdvisoryMappingImport struct {
	ExpectedRevision int `json:"expected_revision"`
	Source string `json:"source"`
	CatalogRevision int `json:"catalog_revision"`
	Mappings []AdvisoryMapping `json:"mappings"`
}

type AdvisoryMappingSet struct {
	Revision int `json:"revision"`
	Source string `json:"source"`
	CatalogRevision int `json:"catalog_revision"`
	CatalogSHA256 string `json:"catalog_sha256"`
	ReviewedAt time.Time `json:"reviewed_at"`
	Actor string `json:"actor"`
	Mappings []AdvisoryMapping `json:"mappings"`
}

func advisoryCatalogReady(c AdvisoryCatalog,source string,now time.Time) bool {
	if c.Source!=source || c.Revision<=0 || !validAdvisorySource(source) || c.ImportedAt.IsZero() || c.AsOf.IsZero() || c.AsOf.After(c.ImportedAt) || c.ImportedAt.After(now) || now.Sub(c.AsOf)>advisoryFresh || now.Sub(c.ImportedAt)>advisoryFresh { return false }
	if !validAdvisoryImport(AdvisoryImport{Source:source,AsOf:c.AsOf,Advisories:c.Advisories},c.ImportedAt) { return false }
	b,e:=json.Marshal(c.Advisories)
	return e==nil && digest(b)==c.NormalizedSHA256
}

type advisoryMappingKey struct {
	CVE string
	Software SoftwareTuple
}

func validateAdvisoryMappings(v []AdvisoryMapping,c AdvisoryCatalog) bool {
	if v==nil || len(v)>advisoryMappingLimit { return false }
	published:=map[string]bool{}
	for _,a:=range c.Advisories { if a.Status=="published" { published[a.CVE]=true } }
	seen:=map[advisoryMappingKey]bool{}
	products:=map[SoftwareTuple]string{}
	for _,m:=range v {
		k:=advisoryMappingKey{m.CVE,m.Software}
		if !published[m.CVE] || !advisoryProductID.MatchString(m.ProductID) || !validSoftware(m.Software) || !validAdvisoryReference(m.EvidenceURL) || seen[k] { return false }
		if p,ok:=products[m.Software];ok && p!=m.ProductID { return false }
		products[m.Software]=m.ProductID
		seen[k]=true
	}
	return true
}

func applyAdvisoryMappings(s State,in AdvisoryMappingImport,now time.Time)(State,int) {
	if !validAdvisorySource(in.Source) || in.ExpectedRevision<0 || in.CatalogRevision<=0 || in.Mappings==nil || len(in.Mappings)>advisoryMappingLimit { return s,422 }
	old:=s.AdvisoryMappings[in.Source]
	c,ok:=s.AdvisoryCatalogs[in.Source]
	if !ok || in.CatalogRevision!=c.Revision || !advisoryCatalogReady(c,in.Source,now) || old.Revision!=in.ExpectedRevision || now.Before(old.ReviewedAt) || old.Revision==int(^uint(0)>>1) { return s,409 }
	if !validateAdvisoryMappings(in.Mappings,c) { return s,422 }
	m:=append([]AdvisoryMapping{},in.Mappings...)
	sort.Slice(m,func(i,j int)bool {
		a,b:=m[i],m[j]
		if a.CVE!=b.CVE { return a.CVE<b.CVE }
		if a.Software.Name!=b.Software.Name { return a.Software.Name<b.Software.Name }
		if a.Software.Publisher!=b.Software.Publisher { return a.Software.Publisher<b.Software.Publisher }
		return a.Software.Version<b.Software.Version
	})
	n:=s
	n.AdvisoryMappings=make(map[string]AdvisoryMappingSet,len(s.AdvisoryMappings)+1)
	for k,v:=range s.AdvisoryMappings { n.AdvisoryMappings[k]=v }
	n.AdvisoryMappings[in.Source]=AdvisoryMappingSet{Revision:old.Revision+1,Source:in.Source,CatalogRevision:c.Revision,CatalogSHA256:c.NormalizedSHA256,ReviewedAt:now.UTC(),Actor:"lab-admin",Mappings:m}
	return n,200
}

// The mapping set must remain bound to the exact retained catalog revision and
// digest. A refresh invalidates prior rules, even when the digest is unchanged.
func advisoryMappingState(s State,source string,now time.Time) string {
	c,ok:=s.AdvisoryCatalogs[source]
	if !ok { return "no_catalog" }
	if !advisoryCatalogReady(c,source,now) { return "catalog_stale_or_invalid" }
	v,ok:=s.AdvisoryMappings[source]
	if !ok { return "no_reviewed_mapping_set" }
	if v.Source!=source || v.CatalogRevision!=c.Revision || v.CatalogSHA256!=c.NormalizedSHA256 { return "catalog_revision_changed" }
	if v.Revision<=0 || v.Actor!="lab-admin" || v.ReviewedAt.IsZero() || v.ReviewedAt.Before(c.ImportedAt) || v.ReviewedAt.After(now) || !validateAdvisoryMappings(v.Mappings,c) { return "invalid_mapping_set" }
	return "ready"
}

type AdvisoryMappingView struct {
	AdvisoryMappingSet
	Status string `json:"status"`
}

type AdvisoryMappingReport struct {
	AsOf time.Time `json:"as_of"`
	Sets []AdvisoryMappingView `json:"sets"`
	Limitation string `json:"limitation"`
}

func makeAdvisoryMappingReport(s State,now time.Time) AdvisoryMappingReport {
	r:=AdvisoryMappingReport{AsOf:now,Sets:[]AdvisoryMappingView{},Limitation:"Exact operator-reviewed registration tuples and local product identifiers, not verified CPE/package identity or upstream affected-version evidence. References are not fetched. Empty set explicitly removes all rules for that source. New catalog revision requires re-review."}
	for _,source:=range []string{advisoryCurated,sourceFixture} {
		if v,ok:=s.AdvisoryMappings[source];ok { r.Sets=append(r.Sets,AdvisoryMappingView{v,advisoryMappingState(s,source,now)}) }
	}
	return r
}

type AdvisoryMatch struct {
	Mapping AdvisoryMapping `json:"mapping"`
	Advisory AdvisoryRecord `json:"advisory"`
}
type AdvisoryMatchReport struct {
	AsOf time.Time `json:"as_of"`
	DeviceID string `json:"device_id"`
	Source string `json:"catalog_source,omitempty"`
	Status string `json:"status"`
	InventoryAt *time.Time `json:"inventory_collected_at,omitempty"`
	CatalogRevision int `json:"catalog_revision,omitempty"`
	MappingRevision int `json:"mapping_revision,omitempty"`
	Matches []AdvisoryMatch `json:"potential_matches"`
	Limitation string `json:"limitation"`
}

func makeAdvisoryMatchReport(s State,d Device,now time.Time) AdvisoryMatchReport {
	r:=AdvisoryMatchReport{AsOf:now,DeviceID:d.ID,Status:"not_assessed",Matches:[]AdvisoryMatch{},Limitation:"Exact match of client-reported machine-wide registration tuple to an operator-asserted affected tuple in a current reviewed mapping set. Potential association only, not independently confirmed vulnerability, executable identity, exploitability or patch state. No match is not evidence of safety. Inventory scope and catalog are incomplete by design. Synthetic and native-reported observations remain separate. No alert or remediation."}
	if d.Disabled { r.Status="device_disabled";return r }
	p:=d.Software
	if p==nil { r.Status="inventory_missing";return r }
	if !validStoredSoftware(p,d.ID) { r.Status="inventory_invalid";return r }
	v:=p.Snapshot
	at:=v.CollectedAt
	r.InventoryAt=&at
	if !cohortFresh(v.CollectedAt,p.ReceivedAt,now,softwareFresh) { r.Status="inventory_stale_or_future";return r }
	if !v.Complete { r.Status="inventory_incomplete";return r }
	source:=advisoryCurated
	if v.Source==sourceFixture { source=sourceFixture }
	r.Source=source
	r.Status=advisoryMappingState(s,source,now)
	if r.Status!="ready" { return r }
	c,m:=s.AdvisoryCatalogs[source],s.AdvisoryMappings[source]
	r.CatalogRevision=c.Revision
	r.MappingRevision=m.Revision
	observed:=map[SoftwareTuple]bool{}
	for _,t:=range v.Software { observed[t]=true }
	records:=map[string]AdvisoryRecord{}
	for _,a:=range c.Advisories { records[a.CVE]=a }
	for _,rule:=range m.Mappings {
		if observed[rule.Software] { r.Matches=append(r.Matches,AdvisoryMatch{rule,records[rule.CVE]}) }
	}
	r.Status="no_exact_mapping_match"
	if len(r.Matches)>0 { r.Status="potential_matches_observed" }
	return r
}

func (a *app) importAdvisoryMappings(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	if r.Header.Get("Origin")!="" || r.Header.Get("Sec-Fetch-Site")!="" { fail(w,403,"browser mutation not supported");return }
	var in AdvisoryMappingImport
	if !decode(w,r,&in) { return }
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	now:=time.Now().UTC()
	n,status:=applyAdvisoryMappings(a.s.s,in,now)
	if status!=200 { fail(w,status,"invalid or conflicting reviewed mapping set");return }
	if err:=evaluateSecurityIncidents(&n,now);err!=nil { fail(w,503,"security notification outbox unavailable");return }
	if a.s.save(n)!=nil { fail(w,503,"mapping state unavailable");return }
	jsonOut(w,200,n.AdvisoryMappings[in.Source])
}

func (a *app) getAdvisoryMappings(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	out:=makeAdvisoryMappingReport(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w,200,out)
}

func (a *app) getAdvisoryMatches(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	id:=r.PathValue("id")
	d,ok:=a.s.s.Devices[id]
	if !ok || d.ID!=id { a.s.mu.Unlock();fail(w,404,"device not found");return }
	out:=makeAdvisoryMatchReport(a.s.s,d,time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w,200,out)
}
