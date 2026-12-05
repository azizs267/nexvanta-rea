package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func riskFixture(source string) AdvisoryRiskImport {
	return AdvisoryRiskImport{Source:source,CatalogRevision:1,Records:[]AdvisoryRiskRecord{
		{CVE:"CVE-2099-90001",CVSSVersion:"3.1",ScoreTenths:75,Exploitation:"unknown",EvidenceURL:"https://example.invalid/review/risk-one"},
		{CVE:"CVE-2099-90002",CVSSVersion:"unknown",ScoreTenths:-1,Exploitation:"reported",EvidenceURL:"https://example.invalid/review/risk-two"},
	}}
}

func TestSecurityPriorityPolicy(t *testing.T) {
	for _,v:=range []struct{score int; exploitation,queue string}{
		{-1,"reported","urgent_review"},{90,"unknown","urgent_review"},
		{89,"unknown","elevated_review"},{70,"unknown","elevated_review"},
		{-1,"unknown","evidence_review"},{69,"unknown","standard_review"},{0,"unknown","standard_review"},
	} {
		p:=SecurityPriority{ScoreTenths:v.score,Exploitation:v.exploitation}
		classifySecurityPriority(&p)
		if p.Queue!=v.queue || p.Reason=="" { t.Fatal(v,p) }
	}
}

func TestAdvisoryRiskValidationAndRevision(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	in:=riskFixture(sourceFixture)
	out,code:=applyAdvisoryRisk(s,in,n)
	if code!=200 || len(s.AdvisoryRisk)!=0 || out.AdvisoryRisk[sourceFixture].Revision!=1 || advisoryRiskState(out,sourceFixture,n)!="ready" { t.Fatal(code,out.AdvisoryRisk) }
	if _,code=applyAdvisoryRisk(out,in,n);code!=409 { t.Fatal(code) }
	for _,kind:=range []string{"duplicate","badscore","badversion","unknown_mismatch","unknown_cve","bad_exploitation","bad_url","null"} {
		x:=riskFixture(sourceFixture)
		switch kind {
		case "duplicate": x.Records=append(x.Records,x.Records[0])
		case "badscore": x.Records[0].ScoreTenths=101
		case "badversion": x.Records[0].CVSSVersion="2.0"
		case "unknown_mismatch": x.Records[1].ScoreTenths=0
		case "unknown_cve": x.Records[0].CVE="CVE-2099-99999"
		case "bad_exploitation": x.Records[0].Exploitation="not_exploited"
		case "bad_url": x.Records[0].EvidenceURL="http://example.invalid/a"
		case "null": x.Records=nil
		}
		if _,code:=applyAdvisoryRisk(s,x,n);code!=422 { t.Fatal(kind,code) }
	}
	refresh:=advisoryFixture(n,sourceFixture)
	refresh.ExpectedRevision=1
	refresh.AsOf=n
	out,code=applyAdvisoryImport(out,refresh,n)
	if code!=200 || advisoryRiskState(out,sourceFixture,n)!="catalog_revision_changed" { t.Fatal(code) }
	in.ExpectedRevision=1
	in.CatalogRevision=2
	in.Records=[]AdvisoryRiskRecord{}
	out,code=applyAdvisoryRisk(out,in,n)
	if code!=200 || advisoryRiskState(out,sourceFixture,n)!="ready" || advisoryRiskState(out,sourceFixture,n.Add(25*time.Hour))!="catalog_unavailable" { t.Fatal(code) }
}

func TestSecurityPrioritiesDistinctCountsAndSources(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	a:=exposureFixture(t,n,advisoryCurated)
	s.AdvisoryCatalogs[advisoryCurated]=a.AdvisoryCatalogs[advisoryCurated]
	s.AdvisoryMappings[advisoryCurated]=a.AdvisoryMappings[advisoryCurated]
	for _,d:=range []Device{exposureDevice(n,"synthetic","1.2.3","1.2.4"),exposureDevice(n,"synthetic","1.2.4"),exposureDevice(n,"native","1.2.3")} {
		s.Devices[d.ID]=d
	}
	s,code:=applyAdvisoryRisk(s,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	r:=makeSecurityPriorities(s,n)
	if len(r.Sources)!=2 || r.Status!="enabled_devices_rule_assessed" { t.Fatal(r) }
	x,y:=r.Sources[0],r.Sources[1]
	if x.RiskStatus!="no_reviewed_risk_set" || len(x.Items)!=2 || x.Items[0].Queue!="evidence_review" || x.Items[0].ScoreTenths!=-1 { t.Fatal(x) }
	if len(y.Items)!=2 || y.Items[0].CVE!="CVE-2099-90002" || y.Items[0].Queue!="urgent_review" || y.Items[0].MatchingDevices!=1 || y.Items[1].Queue!="elevated_review" || y.Items[1].MatchingDevices!=2 { t.Fatal(y) }
	// Inactive review cannot retain old urgency; inventory assessment remains.
	v:=s.AdvisoryRisk[sourceFixture]
	v.CatalogRevision++
	s.AdvisoryRisk[sourceFixture]=v
	r=makeSecurityPriorities(s,n)
	if r.Sources[1].Items[0].Queue!="evidence_review" || r.Sources[1].Items[0].ScoreTenths!=-1 { t.Fatal(r) }
}

func TestSecurityPrioritiesNoMatchesAndGuard(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","9")
	s.Devices[d.ID]=d
	r:=makeSecurityPriorities(s,n)
	if len(r.Sources[1].Items)!=0 || r.Sources[1].Assessed!=1 { t.Fatal(r) }
	for i:=0;i<fleetMaxDevices;i++ { id:=uuid();s.Devices[id]=Device{ID:id} }
	r=makeSecurityPriorities(s,n)
	if r.Status!="scan_limit_exceeded" || len(r.Sources)!=0 { t.Fatal(r) }
}

func TestAdvisoryRiskStrictJSON(t *testing.T) {
	b,e:=json.Marshal(riskFixture(sourceFixture).Records[0])
	if e!=nil { t.Fatal(e) }
	var v AdvisoryRiskRecord
	if json.Unmarshal(b,&v)!=nil { t.Fatal("valid rejected") }
	for _,bad:=range []string{"null","{}",strings.Replace(string(b),"{","{\"cve_id\":\"CVE-2099-90002\",",1),strings.Replace(string(b),"75","null",1),strings.Replace(string(b),"{","{\"extra\":1,",1)} {
		if json.Unmarshal([]byte(bad),&v)==nil { t.Fatal(bad) }
	}
}

func TestAdvisoryRiskAdminPersistence(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	seed:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.3")
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.AdvisoryCatalogs=seed.AdvisoryCatalogs
	next.AdvisoryMappings=seed.AdvisoryMappings
	next.Devices[d.ID]=d
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	b,e:=json.Marshal(riskFixture(sourceFixture))
	if e!=nil { t.Fatal(e) }
	call:=func(method,path string,body []byte,admin,browser bool,want int)*http.Response{
		t.Helper()
		req,e:=http.NewRequest(method,server.URL+path,bytes.NewReader(body))
		if e!=nil { t.Fatal(e) }
		req.Header.Set("Content-Type","application/json")
		if admin { req.SetBasicAuth("lab-admin",string(pw)) }
		if browser { req.Header.Set("Origin","https://example.invalid") }
		resp,e:=c.Do(req)
		if e!=nil { t.Fatal(e) }
		if resp.StatusCode!=want { resp.Body.Close();t.Fatal(resp.StatusCode,want) }
		return resp
	}
	path:="/lab/advisory-risk"
	call("POST",path,b,false,false,401).Body.Close()
	call("POST",path,b,true,true,403).Body.Close()
	call("GET",path,nil,false,false,401).Body.Close()
	call("GET","/lab/security-priorities",nil,false,false,401).Body.Close()
	call("POST",path,b,true,false,200).Body.Close()
	call("POST",path,b,true,false,409).Body.Close()
	call("GET",path,nil,true,false,200).Body.Close()
	resp:=call("GET","/lab/security-priorities",nil,true,false,200)
	defer resp.Body.Close()
	var r SecurityPriorityReport
	if json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Sources)!=2 || len(r.Sources[1].Items)!=2 || r.Sources[1].Items[0].Queue!="urgent_review" || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(r) }
	s,e:=loadStore(dir)
	if e!=nil || s.s.AdvisoryRisk[sourceFixture].Revision!=1 { t.Fatal(e) }
}
