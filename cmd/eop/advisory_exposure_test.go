package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func exposureFixture(t *testing.T,n time.Time,source string) State {
	t.Helper()
	s,in:=mappingFixture(t,n,source)
	in.Mappings=append(in.Mappings,
		AdvisoryMapping{CVE:in.Mappings[0].CVE,ProductID:"demo-erp",Software:SoftwareTuple{"Demo ERP","Demo Systems","1.2.4"},EvidenceURL:"https://example.invalid/reviewed/version"},
		AdvisoryMapping{CVE:"CVE-2099-90002",ProductID:"demo-erp",Software:in.Mappings[0].Software,EvidenceURL:"https://example.invalid/reviewed/version"})
	out,code:=applyAdvisoryMappings(s,in,n)
	if code!=200 { t.Fatal(code) }
	out.Devices=map[string]Device{}
	return out
}

func exposureDevice(n time.Time,source string,versions ...string) Device {
	d:=cohortDevice(n,source,"1.2.3",false)
	d.Software.Snapshot.Software=[]SoftwareTuple{}
	for _,v:=range versions { d.Software.Snapshot.Software=append(d.Software.Snapshot.Software,SoftwareTuple{"Demo ERP","Demo Systems",v}) }
	return d
}

func TestExposureDistinctGroupsAndSourceIsolation(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	a:=exposureFixture(t,n,advisoryCurated)
	s.AdvisoryCatalogs[advisoryCurated]=a.AdvisoryCatalogs[advisoryCurated]
	s.AdvisoryMappings[advisoryCurated]=a.AdvisoryMappings[advisoryCurated]
	for _,d:=range []Device{exposureDevice(n,"synthetic","1.2.3","1.2.4"),exposureDevice(n,"synthetic","1.2.4"),exposureDevice(n,"synthetic","9"),exposureDevice(n,"native","1.2.3")} {
		s.Devices[d.ID]=d
	}
	r:=makeAdvisoryExposure(s,n)
	if r.Status!="enabled_devices_rule_assessed" || r.Coverage.Eligible!=4 || len(r.Sources)!=2 { t.Fatal(r) }
	native,fixture:=r.Sources[0],r.Sources[1]
	if native.Source!=advisoryCurated || native.Assessed!=1 || native.MatchingDevices!=1 || len(native.CVEs)!=2 || native.CVEs[0].MatchingDevices!=1 || native.CVEs[1].MatchingDevices!=1 { t.Fatal(native) }
	if fixture.Source!=sourceFixture || fixture.Assessed!=3 || fixture.MatchingDevices!=2 || fixture.NoMatch!=1 || fixture.Unassessed!=0 || len(fixture.CVEs)!=2 || fixture.CVEs[0]!=(ExposureGroup{"CVE-2099-90001",2}) || fixture.CVEs[1]!=(ExposureGroup{"CVE-2099-90002",1}) || len(fixture.Products)!=1 || fixture.Products[0].MatchingDevices!=2 { t.Fatal(fixture) }
}

func TestExposureCoveragePartition(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	for _,kind:=range []string{"missing","invalid","stale","incomplete","disabled","wrong_key","future","eligible","native_no_catalog"} {
		d:=exposureDevice(n,"synthetic","1.2.3")
		id:=d.ID
		switch kind {
		case "missing": d.Software=nil
		case "invalid": d.Software.Snapshot.DeviceID=uuid()
		case "stale": d.Software.Snapshot.CollectedAt=n.Add(-25*time.Hour);d.Software.ReceivedAt=d.Software.Snapshot.CollectedAt
		case "incomplete": d.Software.Snapshot.Complete=false
		case "disabled": d.Disabled=true
		case "wrong_key": id=uuid()
		case "future": d.Software.ReceivedAt=n.Add(time.Second);d.Software.Snapshot.CollectedAt=d.Software.ReceivedAt
		case "native_no_catalog": d.Software.Snapshot.Source=softwareWindows
		}
		s.Devices[id]=d
	}
	r:=makeAdvisoryExposure(s,n)
	c:=r.Coverage
	if r.Status!="partial_rule_assessment" || c.Registered!=9 || c.Enabled!=8 || c.Disabled!=1 || c.Missing!=1 || c.Invalid!=2 || c.Stale!=2 || c.Incomplete!=1 || c.Eligible!=2 { t.Fatal(r) }
	if c.Enabled!=c.Missing+c.Invalid+c.Stale+c.Incomplete+c.Eligible || r.Sources[0].Unassessed!=1 || r.Sources[0].Assessed!=0 || r.Sources[0].Status!="no_catalog" || r.Sources[1].Assessed!=1 || r.Sources[1].MatchingDevices!=1 { t.Fatal(r) }
}

func TestExposureEmptyAndInvalidatedRules(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.3")
	s.Devices[d.ID]=d
	refresh:=advisoryFixture(n,sourceFixture)
	refresh.ExpectedRevision=1
	refresh.AsOf=n
	s,code:=applyAdvisoryImport(s,refresh,n)
	if code!=200 { t.Fatal(code) }
	r:=makeAdvisoryExposure(s,n)
	if r.Sources[1].Status!="catalog_revision_changed" || r.Sources[1].Unassessed!=1 || r.Sources[1].Assessed!=0 || len(r.Sources[1].CVEs)!=0 { t.Fatal(r) }
	s,code=applyAdvisoryMappings(s,AdvisoryMappingImport{ExpectedRevision:1,Source:sourceFixture,CatalogRevision:2,Mappings:[]AdvisoryMapping{}},n)
	if code!=200 { t.Fatal(code) }
	r=makeAdvisoryExposure(s,n)
	if r.Status!="not_assessed" || r.Sources[1].Status!="no_active_reviewed_rules" || r.Sources[1].Unassessed!=1 || r.Sources[1].NoMatch!=0 { t.Fatal(r) }
}

func TestExposureZeroGroupsAndScanGuard(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","9")
	s.Devices[d.ID]=d
	r:=makeAdvisoryExposure(s,n)
	if r.Sources[1].NoMatch!=1 || len(r.Sources[1].CVEs)!=2 || r.Sources[1].CVEs[0]!=(ExposureGroup{"CVE-2099-90001",0}) || r.Sources[1].CVEs[1]!=(ExposureGroup{"CVE-2099-90002",0}) { t.Fatal(r) }
	for i:=0;i<fleetMaxDevices;i++ { id:=uuid();s.Devices[id]=Device{ID:id} }
	r=makeAdvisoryExposure(s,n)
	if r.Status!="scan_limit_exceeded" || len(r.Sources)!=0 || r.Coverage.Registered!=fleetMaxDevices+1 || r.Coverage.Enabled!=0 { t.Fatal(r) }
}

func TestExposureAdminJSONAndHTML(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	seed:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.3")
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.AdvisoryCatalogs=seed.AdvisoryCatalogs
	next.AdvisoryMappings=seed.AdvisoryMappings
	next.Devices[d.ID]=d
	err:=a.s.save(next)
	a.s.mu.Unlock()
	if err!=nil { t.Fatal(err) }
	pw,err:=read(dir,"admin-password")
	if err!=nil { t.Fatal(err) }
	for _,path:=range []string{"/lab/advisory-exposure","/lab/advisory-exposure-report"} {
		resp,err:=c.Get(server.URL+path)
		if err!=nil { t.Fatal(err) }
		resp.Body.Close()
		if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
		req,_:=http.NewRequest("GET",server.URL+path,nil)
		req.SetBasicAuth("lab-admin",string(pw))
		resp,err=c.Do(req)
		if err!=nil { t.Fatal(err) }
		b,err:=io.ReadAll(resp.Body)
		resp.Body.Close()
		if err!=nil || resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" || strings.Contains(string(b),d.ID) || strings.Contains(string(b),"Demo ERP") || strings.Contains(string(b),"https://example.invalid") || strings.Contains(string(b),string(pw)) { t.Fatal(resp.StatusCode,string(b)) }
		if path=="/lab/advisory-exposure" {
			var r AdvisoryExposureReport
			if json.Unmarshal(b,&r)!=nil || len(r.Sources)!=2 || r.Sources[1].MatchingDevices!=1 { t.Fatal(r) }
		} else if !strings.Contains(resp.Header.Get("Content-Type"),"text/html") || !strings.Contains(string(b),"Potential advisory associations") || !strings.Contains(string(b),"CVE-2099-90001") { t.Fatal(string(b)) }
	}
}
