package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func advisoryFixture(n time.Time,source string) AdvisoryImport {
	return AdvisoryImport{Source:source,AsOf:n.Add(-time.Minute),Advisories:[]AdvisoryRecord{
		{CVE:"CVE-2099-90002",Status:"published",PublishedAt:n.Add(-48*time.Hour),ModifiedAt:n.Add(-2*time.Hour),Reference:"https://example.invalid/advisories/test-two"},
		{CVE:"CVE-2099-90001",Status:"published",PublishedAt:n.Add(-48*time.Hour),ModifiedAt:n.Add(-2*time.Hour),Reference:"https://example.invalid/advisories/test-one"},
	}}
}

func TestAdvisorySourceIsolationAndRevision(t *testing.T) {
	n:=time.Now().UTC()
	s:=State{}
	in:=advisoryFixture(n,sourceFixture)
	a,code:=applyAdvisoryImport(s,in,n)
	if code!=200 || len(s.AdvisoryCatalogs)!=0 || len(a.AdvisoryCatalogs)!=1 { t.Fatal(code,a.AdvisoryCatalogs) }
	v:=a.AdvisoryCatalogs[sourceFixture]
	if v.Revision!=1 || v.Advisories[0].CVE!="CVE-2099-90001" || len(v.NormalizedSHA256)!=64 || v.Actor!="lab-admin" { t.Fatal(v) }
	in.Source=advisoryCurated
	b,code:=applyAdvisoryImport(a,in,n)
	if code!=200 || len(a.AdvisoryCatalogs)!=1 || len(b.AdvisoryCatalogs)!=2 || b.AdvisoryCatalogs[advisoryCurated].Revision!=1 { t.Fatal(code,b.AdvisoryCatalogs) }
	in.Source=sourceFixture
	if _,code=applyAdvisoryImport(b,in,n);code!=409 { t.Fatal(code) }
	in.ExpectedRevision=1
	if _,code=applyAdvisoryImport(b,in,n);code!=409 { t.Fatal(code) }
	in.AsOf=n
	in.Advisories=in.Advisories[:1]
	c,code:=applyAdvisoryImport(b,in,n)
	if code!=200 || len(b.AdvisoryCatalogs[sourceFixture].Advisories)!=2 || c.AdvisoryCatalogs[sourceFixture].Revision!=2 || len(c.AdvisoryCatalogs[sourceFixture].Advisories)!=1 { t.Fatal(code,c.AdvisoryCatalogs) }
	r:=makeAdvisoryReport(c,n.Add(25*time.Hour))
	if len(r.Catalogs)!=2 || r.Catalogs[0].Freshness!="stale_or_future" || r.Catalogs[1].Freshness!="stale_or_future" { t.Fatal(r) }
}

func TestAdvisoryValidation(t *testing.T) {
	n:=time.Now().UTC()
	for _,kind:=range []string{"source","future","stale","duplicate","empty","limit","id","status","badtime","modified_future","url_scheme","userinfo","query","fragment","port","missing_path"} {
		in:=advisoryFixture(n,sourceFixture)
		switch kind {
		case "source": in.Source="unknown"
		case "future": in.AsOf=n.Add(time.Second)
		case "stale": in.AsOf=n.Add(-31*24*time.Hour)
		case "duplicate": in.Advisories[1]=in.Advisories[0]
		case "empty": in.Advisories=nil
		case "limit": in.Advisories=make([]AdvisoryRecord,advisoryLimit+1)
		case "id": in.Advisories[0].CVE="cve-2025-1"
		case "status": in.Advisories[0].Status="safe"
		case "badtime": in.Advisories[0].ModifiedAt=in.Advisories[0].PublishedAt.Add(-time.Second)
		case "modified_future": in.Advisories[0].ModifiedAt=n
		case "url_scheme": in.Advisories[0].Reference="http://example.invalid/a"
		case "userinfo": in.Advisories[0].Reference="https://user@example.invalid/a"
		case "query": in.Advisories[0].Reference="https://example.invalid/a?token=secret"
		case "fragment": in.Advisories[0].Reference="https://example.invalid/a#x"
		case "port": in.Advisories[0].Reference="https://example.invalid:8443/a"
		case "missing_path": in.Advisories[0].Reference="https://example.invalid"
		}
		if _,code:=applyAdvisoryImport(State{},in,n);code!=422 { t.Fatal(kind,code) }
	}
}

func TestAdvisoryModificationGuard(t *testing.T) {
	n:=time.Now().UTC()
	in:=advisoryFixture(n,sourceFixture)
	s,code:=applyAdvisoryImport(State{},in,n)
	if code!=200 { t.Fatal(code) }
	in.ExpectedRevision=1
	in.AsOf=n
	in.Advisories[0].Status="withdrawn"
	if _,code=applyAdvisoryImport(s,in,n);code!=409 { t.Fatal(code) }
	in.Advisories[0].ModifiedAt=in.Advisories[0].ModifiedAt.Add(-time.Second)
	if _,code=applyAdvisoryImport(s,in,n);code!=409 { t.Fatal(code) }
	in.Advisories[0].ModifiedAt=n.Add(-time.Second)
	out,code:=applyAdvisoryImport(s,in,n)
	if code!=200 || out.AdvisoryCatalogs[sourceFixture].Advisories[1].Status!="withdrawn" || s.AdvisoryCatalogs[sourceFixture].Advisories[1].Status!="published" { t.Fatal(code,out.AdvisoryCatalogs) }
}

func TestAdvisoryStrictRecordJSON(t *testing.T) {
	b,e:=json.Marshal(advisoryFixture(time.Now().UTC(),sourceFixture).Advisories[0])
	if e!=nil { t.Fatal(e) }
	var out AdvisoryRecord
	if json.Unmarshal(b,&out)!=nil { t.Fatal("valid object rejected") }
	for _,v:=range []string{strings.Replace(string(b),"{","{\"cve_id\":\"CVE-2099-99999\",",1),strings.Replace(string(b),"{","{\"unknown\":1,",1),strings.Replace(string(b),"\"published\"","null",1),"{}","null"} {
		if json.Unmarshal([]byte(v),&out)==nil { t.Fatal("accepted",v) }
	}
}

func TestAdvisoryAuthenticatedImportAndPersistence(t *testing.T) {
	dir,_,server,c,_:=lab(t)
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	in:=advisoryFixture(time.Now().UTC(),sourceFixture)
	b,e:=json.Marshal(in)
	if e!=nil { t.Fatal(e) }
	u:=server.URL+"/lab/advisories"
	call:=func(method string,body []byte,admin,browser bool,want int) *http.Response {
		t.Helper()
		req,e:=http.NewRequest(method,u,bytes.NewReader(body))
		if e!=nil { t.Fatal(e) }
		req.Header.Set("Content-Type","application/json")
		if admin { req.SetBasicAuth("lab-admin",string(pw)) }
		if browser { req.Header.Set("Origin","https://example.invalid") }
		resp,e:=c.Do(req)
		if e!=nil { t.Fatal(e) }
		if resp.StatusCode!=want { resp.Body.Close();t.Fatal(resp.StatusCode,want) }
		return resp
	}
	call("GET",nil,false,false,401).Body.Close()
	call("POST",b,false,false,401).Body.Close()
	call("POST",b,true,true,403).Body.Close()
	call("POST",b,true,false,200).Body.Close()
	call("POST",b,true,false,409).Body.Close()
	call("POST",[]byte(strings.Replace(string(b),"{","{\"expected_revision\":0,",1)),true,false,400).Body.Close()
	call("POST",bytes.Repeat([]byte(" "),maxBody+1),true,false,413).Body.Close()
	s,e:=loadStore(dir)
	if e!=nil || s.s.AdvisoryCatalogs[sourceFixture].Revision!=1 { t.Fatal(e) }
	resp:=call("GET",nil,true,false,200)
	defer resp.Body.Close()
	var r AdvisoryReport
	if json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Catalogs)!=1 || r.Catalogs[0].Freshness!="recent_import" || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(r) }
}
