package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func diagnosticHas(r UnifiedDiagnosticReport,code string) bool {
	for _,f:=range r.Findings { if f.Code==code { return true } }
	return false
}

func TestUnifiedDiagnosticsEvidenceAndSources(t *testing.T) {
	n:=time.Now().UTC()
	id:=uuid()
	s,a:=changeInputs(id,n)
	d:=Device{ID:id,Reliability:s,Application:a}
	r:=makeUnifiedDiagnostics(d,n)
	if r.RootCause!="unknown" || !diagnosticHas(r,"repeated_application_signature") || !diagnosticHas(r,"prior_update_marker_association") || len(r.Coverage)!=6 { t.Fatal(r) }
	a.Snapshot.Source=sourceApplication
	r=makeUnifiedDiagnostics(d,n)
	for _,f:=range r.Findings {
		if f.Code=="prior_update_marker_association" && len(f.ApplicationRecords)>0 { t.Fatal(f) }
	}
	if !diagnosticHas(r,"repeated_application_signature") { t.Fatal(r) }
}

func TestUnifiedDiagnosticsResourceCorrelation(t *testing.T) {
	n:=time.Now().UTC()
	id:=uuid()
	b:=n.Add(-10*time.Minute)
	s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,b),unclean(2,b)},false},n}
	p:=&StoredPerformance{perfInput(id,n),n}
	d:=Device{ID:id,Reliability:s,Performance:p}
	r:=makeUnifiedDiagnostics(d,n)
	if !diagnosticHas(r,"resource_pressure_before_boot_observation") || diagnosticHas(r,"current_resource_pressure") || r.RootCause!="unknown" { t.Fatal(r) }
	s.Snapshot.Source=sourceWindows
	if r=makeUnifiedDiagnostics(d,n);diagnosticHas(r,"resource_pressure_before_boot_observation") { t.Fatal(r) }
	p.Snapshot.Samples[len(p.Snapshot.Samples)-1].CPU=9000
	if r=makeUnifiedDiagnostics(d,n);!diagnosticHas(r,"current_resource_pressure") { t.Fatal(r) }
}

func TestUnifiedDiagnosticsQualityGates(t *testing.T) {
	n:=time.Now().UTC()
	id:=uuid()
	s,a:=changeInputs(id,n)
	s.Snapshot.Truncated=true
	a.Snapshot.DeviceID=uuid()
	d:=Device{ID:id,Reliability:s,Application:a}
	r:=makeUnifiedDiagnostics(d,n)
	if len(r.Findings)!=0 || r.Status!="evidence_unavailable" || r.Coverage[1].Status!="incomplete" || r.Coverage[2].Status!="invalid" { t.Fatal(r) }
	s,a=changeInputs(id,n)
	d.Reliability,d.Application=s,a
	if r=makeUnifiedDiagnostics(d,n.Add(time.Hour));len(r.Findings)!=0 || r.Coverage[1].Status!="stale" { t.Fatal(r) }
	d.Disabled=true
	if r=makeUnifiedDiagnostics(d,n);r.Status!="device_disabled" || len(r.Findings)!=0 { t.Fatal(r) }
}

func TestUnifiedDiagnosticsAuthorizedReports(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	s,a:=changeInputs(out.DeviceID,n)
	status(t,dc,srv.URL+"/lab/agent/reliability","",j(t,s.Snapshot),200)
	status(t,dc,srv.URL+"/lab/agent/application","",j(t,a.Snapshot),200)
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	for _,path:=range []string{"/lab/unified-diagnostics/","/lab/unified-diagnostics-report/"} {
		url:=srv.URL+path+out.DeviceID
		resp,e:=c.Get(url)
		if e!=nil { t.Fatal(e) }
		resp.Body.Close()
		if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
		req,e:=http.NewRequest("GET",url,nil)
		if e!=nil { t.Fatal(e) }
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil { t.Fatal(e) }
		body,e:=io.ReadAll(resp.Body)
		resp.Body.Close()
		if e!=nil || resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,e) }
		if strings.Contains(path,"-report") {
			if !strings.Contains(string(body),"Unified endpoint diagnostics") || !strings.Contains(string(body),"prior_update_marker_association") { t.Fatal(string(body)) }
		} else {
			var r UnifiedDiagnosticReport
			if json.Unmarshal(body,&r)!=nil || r.RootCause!="unknown" || !diagnosticHas(r,"repeated_application_signature") { t.Fatal(string(body)) }
		}
	}
}
