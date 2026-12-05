package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

const advisoryCurated = "operator_curated"
const advisoryLimit = 50
const advisoryFresh = 24*time.Hour
const advisoryImportAge = 30*24*time.Hour

var advisoryID = regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]{4,19}$`)
var advisoryHost = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,251}[a-zA-Z0-9]$`)

type AdvisoryRecord struct {
	CVE string `json:"cve_id"`
	Status string `json:"reported_status"`
	PublishedAt time.Time `json:"published_at"`
	ModifiedAt time.Time `json:"modified_at"`
	Reference string `json:"reference_url"`
}

// Nested strictness matters: duplicate, unknown, missing and null fields are
// rejected rather than accepting the last assertion in a JSON object.
func (v *AdvisoryRecord) UnmarshalJSON(b []byte) error {
	d:=json.NewDecoder(bytes.NewReader(b))
	start,e:=d.Token()
	if e!=nil || start!=json.Delim('{') { return errors.New("advisory object required") }
	var out AdvisoryRecord
	seen:=map[string]bool{}
	for d.More() {
		k,e:=d.Token()
		name,ok:=k.(string)
		if e!=nil || !ok || seen[name] { return errors.New("invalid advisory field") }
		seen[name]=true
		var value json.RawMessage
		if d.Decode(&value)!=nil || bytes.Equal(bytes.TrimSpace(value),[]byte("null")) { return errors.New("invalid advisory value") }
		var dst any
		switch name {
		case "cve_id": dst=&out.CVE
		case "reported_status": dst=&out.Status
		case "published_at": dst=&out.PublishedAt
		case "modified_at": dst=&out.ModifiedAt
		case "reference_url": dst=&out.Reference
		default: return errors.New("unknown advisory field")
		}
		if json.Unmarshal(value,dst)!=nil { return errors.New("invalid advisory value") }
	}
	if end,e:=d.Token();e!=nil || end!=json.Delim('}') || len(seen)!=5 || d.Decode(new(any))!=io.EOF { return errors.New("incomplete advisory record") }
	*v=out
	return nil
}

type AdvisoryImport struct {
	ExpectedRevision int `json:"expected_revision"`
	Source string `json:"source"`
	AsOf time.Time `json:"as_of"`
	Advisories []AdvisoryRecord `json:"advisories"`
}

type AdvisoryCatalog struct {
	Revision int `json:"revision"`
	Source string `json:"source"`
	AsOf time.Time `json:"as_of"`
	ImportedAt time.Time `json:"imported_at"`
	Actor string `json:"actor"`
	NormalizedSHA256 string `json:"normalized_sha256"`
	Advisories []AdvisoryRecord `json:"advisories"`
}

type AdvisoryCatalogView struct {
	AdvisoryCatalog
	Freshness string `json:"freshness"`
}

type AdvisoryReport struct {
	AsOf time.Time `json:"as_of"`
	Catalogs []AdvisoryCatalogView `json:"catalogs"`
	Limitation string `json:"limitation"`
}

func validAdvisorySource(s string) bool { return s==advisoryCurated || s==sourceFixture }

// A stored reference is an unverified operator assertion, never a fetch target.
// Restrict URLs to a narrow ASCII HTTPS form; no credentials/query/fragment.
func validAdvisoryReference(s string) bool {
	if len(s)>256 || !strings.HasPrefix(s,"https://") { return false }
	for _, c:=range s { if c<33 || c>126 || c=='\\' { return false } }
	u,e:=url.Parse(s)
	return e==nil && u.Scheme=="https" && u.Opaque=="" && u.User==nil && u.Host==u.Hostname() && advisoryHost.MatchString(u.Host) && strings.Contains(u.Host,".") && !strings.Contains(u.Host,"..") && u.RawQuery=="" && !u.ForceQuery && u.Fragment=="" && !strings.Contains(s,"#") && u.Path!="" && u.Path!="/"
}

func validAdvisoryImport(in AdvisoryImport,now time.Time) bool {
	if !validAdvisorySource(in.Source) || in.ExpectedRevision<0 || in.AsOf.IsZero() || in.AsOf.After(now) || now.Sub(in.AsOf)>advisoryImportAge || len(in.Advisories)==0 || len(in.Advisories)>advisoryLimit { return false }
	seen:=map[string]bool{}
	for _, v:=range in.Advisories {
		if !advisoryID.MatchString(v.CVE) || seen[v.CVE] || (v.Status!="published" && v.Status!="withdrawn") || v.PublishedAt.IsZero() || v.PublishedAt.Year()<1999 || v.ModifiedAt.Before(v.PublishedAt) || v.ModifiedAt.After(in.AsOf) || !validAdvisoryReference(v.Reference) { return false }
		seen[v.CVE]=true
	}
	return true
}

// Copy-on-write: caller persists atomically under the store lock. A newer
// catalog may omit entries; absence is not withdrawal or proof of safety.
func applyAdvisoryImport(s State,in AdvisoryImport,now time.Time) (State,int) {
	if !validAdvisoryImport(in,now) { return s,422 }
	old,ok:=s.AdvisoryCatalogs[in.Source]
	if in.ExpectedRevision!=old.Revision || (ok && (!in.AsOf.After(old.AsOf) || now.Before(old.ImportedAt))) || old.Revision==int(^uint(0)>>1) { return s,409 }
	records:=append([]AdvisoryRecord(nil),in.Advisories...)
	for i:=range records {
		records[i].PublishedAt=records[i].PublishedAt.UTC()
		records[i].ModifiedAt=records[i].ModifiedAt.UTC()
	}
	sort.Slice(records,func(i,j int)bool{return records[i].CVE<records[j].CVE})
	// Reject known-record modification time regression or conflicting metadata
	// at the same modification time. Disappearance remains unknown.
	prior:=map[string]AdvisoryRecord{}
	for _,v:=range old.Advisories { prior[v.CVE]=v }
	for _,v:=range records {
		if p,ok:=prior[v.CVE];ok {
			if v.ModifiedAt.Before(p.ModifiedAt) || (v.ModifiedAt.Equal(p.ModifiedAt) && (v.Status!=p.Status || !v.PublishedAt.Equal(p.PublishedAt) || v.Reference!=p.Reference)) { return s,409 }
		}
	}
	// Digest the normalized records, not the original upstream document.
	b,e:=json.Marshal(records)
	if e!=nil { return s,422 }
	n:=s
	n.AdvisoryCatalogs=make(map[string]AdvisoryCatalog,len(s.AdvisoryCatalogs)+1)
	for k,v:=range s.AdvisoryCatalogs { n.AdvisoryCatalogs[k]=v }
	n.AdvisoryCatalogs[in.Source]=AdvisoryCatalog{Revision:old.Revision+1,Source:in.Source,AsOf:in.AsOf.UTC(),ImportedAt:now.UTC(),Actor:"lab-admin",NormalizedSHA256:digest(b),Advisories:records}
	return n,200
}

func makeAdvisoryReport(s State,now time.Time) AdvisoryReport {
	r:=AdvisoryReport{AsOf:now,Catalogs:[]AdvisoryCatalogView{},Limitation:"Bounded operator-asserted catalog, not a complete or independently verified vulnerability feed. Source and reference assertions are not verified or fetched. Digest identifies normalized stored records, not upstream authenticity. Freshness is declared catalog as-of and server import age, not upstream verification. Missing records are not withdrawn or safe. Synthetic data separate. No product mapping, affected versions, CVSS, exposure, patch or remediation determination."}
	for _,source:=range []string{advisoryCurated,sourceFixture} {
		if v,ok:=s.AdvisoryCatalogs[source];ok {
			q:="recent_import"
			if v.AsOf.IsZero() || v.ImportedAt.IsZero() || v.AsOf.After(v.ImportedAt) || v.ImportedAt.After(now) || now.Sub(v.AsOf)>advisoryFresh || now.Sub(v.ImportedAt)>advisoryFresh { q="stale_or_future" }
			r.Catalogs=append(r.Catalogs,AdvisoryCatalogView{v,q})
		}
	}
	return r
}

func (a *app) importAdvisories(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	if r.Header.Get("Origin")!="" || r.Header.Get("Sec-Fetch-Site")!="" { fail(w,403,"browser mutation not supported");return }
	var in AdvisoryImport
	if !decode(w,r,&in) { return }
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	now:=time.Now().UTC()
	n,status:=applyAdvisoryImport(a.s.s,in,now)
	if status!=200 { fail(w,status,"invalid or conflicting advisory catalog");return }
	if err:=evaluateSecurityIncidents(&n,now);err!=nil { fail(w,503,"security notification outbox unavailable");return }
	if a.s.save(n)!=nil { fail(w,503,"advisory state unavailable");return }
	jsonOut(w,200,n.AdvisoryCatalogs[in.Source])
}

func (a *app) getAdvisories(w http.ResponseWriter,r *http.Request) {
	if !a.admin(w,r) { return }
	a.s.mu.Lock()
	out:=makeAdvisoryReport(a.s.s,time.Now().UTC())
	a.s.mu.Unlock()
	jsonOut(w,200,out)
}
