package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func mappingFixture(t *testing.T,n time.Time,source string)(State,AdvisoryMappingImport) {
	t.Helper()
	s,status:=applyAdvisoryImport(State{},advisoryFixture(n,source),n)
	if status!=200 { t.Fatal(status) }
	in:=AdvisoryMappingImport{Source:source,CatalogRevision:1,Mappings:[]AdvisoryMapping{{CVE:"CVE-2099-90001",ProductID:"demo-erp",Software:SoftwareTuple{"Demo ERP","Demo Systems","1.2.3"},EvidenceURL:"https://example.invalid/reviewed/version"}}}
	return s,in
}

func TestAdvisoryMappingExactMatchAndSourceIsolation(t *testing.T) {
	n:=time.Now().UTC()
	s,in:=mappingFixture(t,n,sourceFixture)
	s,code:=applyAdvisoryMappings(s,in,n)
	if code!=200 { t.Fatal(code) }
	d:=cohortDevice(n,"synthetic","1.2.3",false)
	d.Software.Snapshot.Software=[]SoftwareTuple{in.Mappings[0].Software}
	r:=makeAdvisoryMatchReport(s,d,n)
	if r.Status!="potential_matches_observed" || len(r.Matches)!=1 || r.Matches[0].Advisory.CVE!=in.Mappings[0].CVE || r.MappingRevision!=1 { t.Fatal(r) }
	for _,v:=range []SoftwareTuple{{"Demo ERP","Demo Systems","1.2.30"},{"Demo ERP","Other Systems","1.2.3"},{"demo ERP","Demo Systems","1.2.3"}} {
		d.Software.Snapshot.Software=[]SoftwareTuple{v}
		if r:=makeAdvisoryMatchReport(s,d,n);r.Status!="no_exact_mapping_match" || len(r.Matches)!=0 { t.Fatal(r) }
	}
	d.Software.Snapshot.Software=[]SoftwareTuple{in.Mappings[0].Software}
	d.Software.Snapshot.Source=softwareWindows
	if r:=makeAdvisoryMatchReport(s,d,n);r.Status!="no_catalog" || len(r.Matches)!=0 { t.Fatal(r) }
}

func TestAdvisoryMappingRevisionAndRevocation(t *testing.T) {
	n:=time.Now().UTC()
	s,in:=mappingFixture(t,n,sourceFixture)
	a,code:=applyAdvisoryMappings(s,in,n)
	if code!=200 || len(s.AdvisoryMappings)!=0 { t.Fatal(code) }
	if _,code=applyAdvisoryMappings(a,in,n);code!=409 { t.Fatal(code) }
	refresh:=advisoryFixture(n,sourceFixture)
	refresh.ExpectedRevision=1
	refresh.AsOf=n
	b,code:=applyAdvisoryImport(a,refresh,n)
	if code!=200 || advisoryMappingState(b,sourceFixture,n)!="catalog_revision_changed" { t.Fatal(code) }
	in.ExpectedRevision=1
	in.CatalogRevision=2
	in.Mappings=[]AdvisoryMapping{}
	c,code:=applyAdvisoryMappings(b,in,n)
	if code!=200 || advisoryMappingState(c,sourceFixture,n)!="ready" || len(c.AdvisoryMappings[sourceFixture].Mappings)!=0 || len(b.AdvisoryMappings[sourceFixture].Mappings)!=1 { t.Fatal(code) }
	if advisoryMappingState(c,sourceFixture,n.Add(25*time.Hour))!="catalog_stale_or_invalid" { t.Fatal("stale catalog accepted") }
}

func TestAdvisoryMappingValidation(t *testing.T) {
	n:=time.Now().UTC()
	for _,kind:=range []string{"duplicate","unknown_cve","withdrawn","invalid_product","invalid_version","bad_reference","conflicting_product","null","limit"} {
		s,in:=mappingFixture(t,n,sourceFixture)
		switch kind {
		case "duplicate": in.Mappings=append(in.Mappings,in.Mappings[0])
		case "unknown_cve": in.Mappings[0].CVE="CVE-2099-99999"
		case "withdrawn":
			refresh:=advisoryFixture(n,sourceFixture)
			refresh.ExpectedRevision=1
			refresh.AsOf=n
			refresh.Advisories[1].Status="withdrawn"
			refresh.Advisories[1].ModifiedAt=n
			var status int
			s,status=applyAdvisoryImport(s,refresh,n)
			if status!=200 { t.Fatal(status) }
			in.CatalogRevision=2
		case "invalid_product": in.Mappings[0].ProductID="Invalid ID"
		case "invalid_version": in.Mappings[0].Software.Version="*"
		case "bad_reference": in.Mappings[0].EvidenceURL="http://example.invalid/a"
		case "conflicting_product": m:=in.Mappings[0];m.CVE="CVE-2099-90002";m.ProductID="another-product";in.Mappings=append(in.Mappings,m)
		case "null": in.Mappings=nil
		case "limit": in.Mappings=make([]AdvisoryMapping,advisoryMappingLimit+1)
		}
		if _,code:=applyAdvisoryMappings(s,in,n);code!=422 { t.Fatal(kind,code) }
	}
}

func TestAdvisoryMatchInventoryGuards(t *testing.T) {
	n:=time.Now().UTC()
	s,in:=mappingFixture(t,n,sourceFixture)
	s,code:=applyAdvisoryMappings(s,in,n)
	if code!=200 { t.Fatal(code) }
	for _,kind:=range []string{"disabled","missing","invalid","incomplete","stale","future"} {
		d:=cohortDevice(n,"synthetic","1.2.3",false)
		d.Software.Snapshot.Software=[]SoftwareTuple{in.Mappings[0].Software}
		switch kind {
		case "disabled": d.Disabled=true
		case "missing": d.Software=nil
		case "invalid": d.Software.Snapshot.DeviceID=uuid()
		case "incomplete": d.Software.Snapshot.Complete=false
		case "stale": d.Software.Snapshot.CollectedAt=n.Add(-25*time.Hour);d.Software.ReceivedAt=d.Software.Snapshot.CollectedAt
		case "future": d.Software.ReceivedAt=n.Add(time.Second);d.Software.Snapshot.CollectedAt=d.Software.ReceivedAt
		}
		if r:=makeAdvisoryMatchReport(s,d,n);len(r.Matches)!=0 || r.Status=="no_exact_mapping_match" { t.Fatal(kind,r) }
	}
}

func TestAdvisoryMappingStrictJSON(t *testing.T) {
	_,in:=mappingFixture(t,time.Now().UTC(),sourceFixture)
	b,e:=json.Marshal(in.Mappings[0])
	if e!=nil { t.Fatal(e) }
	var v AdvisoryMapping
	if json.Unmarshal(b,&v)!=nil { t.Fatal("valid mapping rejected") }
	for _,bad:=range []string{"null","{}",strings.Replace(string(b),"{","{\"cve_id\":\"CVE-2099-90002\",",1),strings.Replace(string(b),"{","{\"extra\":1,",1),strings.Replace(string(b),"\"name\":","\"unknown\":",1)} {
		if json.Unmarshal([]byte(bad),&v)==nil { t.Fatal(bad) }
	}
}

func TestAdvisoryMappingAdminPersistenceAndMatch(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	seed,in:=mappingFixture(t,n,sourceFixture)
	d:=cohortDevice(n,"synthetic","1.2.3",false)
	d.Software.Snapshot.Software=[]SoftwareTuple{in.Mappings[0].Software}
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.AdvisoryCatalogs=seed.AdvisoryCatalogs
	next.Devices[d.ID]=d
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	b,e:=json.Marshal(in)
	if e!=nil { t.Fatal(e) }
	call:=func(method,path string,body []byte,admin,browser bool,want int)*http.Response {
		t.Helper()
		req,e:=http.NewRequest(method,server.URL+path,bytes.NewReader(body))
		if e!=nil { t.Fatal(e) }
		req.Header.Set("Content-Type","application/json")
		if admin { req.SetBasicAuth("lab-admin",string(pw)) }
		if browser { req.Header.Set("Sec-Fetch-Site","same-origin") }
		resp,e:=c.Do(req)
		if e!=nil { t.Fatal(e) }
		if resp.StatusCode!=want { resp.Body.Close();t.Fatal(resp.StatusCode,want) }
		return resp
	}
	path:="/lab/advisory-mappings"
	match:="/lab/advisory-matches/"+d.ID
	call("POST",path,b,false,false,401).Body.Close()
	call("GET",path,nil,false,false,401).Body.Close()
	call("GET",match,nil,false,false,401).Body.Close()
	call("POST",path,b,true,true,403).Body.Close()
	call("POST",path,b,true,false,200).Body.Close()
	call("POST",path,b,true,false,409).Body.Close()
	call("GET",path,nil,true,false,200).Body.Close()
	call("GET","/lab/advisory-matches/"+uuid(),nil,true,false,404).Body.Close()
	resp:=call("GET",match,nil,true,false,200)
	defer resp.Body.Close()
	var report AdvisoryMatchReport
	if json.NewDecoder(resp.Body).Decode(&report)!=nil || report.Status!="potential_matches_observed" || len(report.Matches)!=1 || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(report) }
	s,e:=loadStore(dir)
	if e!=nil || s.s.AdvisoryMappings[sourceFixture].Revision!=1 || len(s.s.AdvisoryMappings[sourceFixture].Mappings)!=1 { t.Fatal(e) }
}
