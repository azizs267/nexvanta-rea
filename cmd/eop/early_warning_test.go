package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func earlyWarningFixture(n time.Time,id string) Device {
	samples:=[]PerformanceSample{}
	for i:=6;i>=0;i-- {samples=append(samples,PerformanceSample{n.Add(-time.Duration(i)*time.Minute),9500,9200,8000})}
	ev:=[]ReliabilityEvent{}
	for i,h:=range []int{30,18,10,2} {
		at:=n.Add(-time.Duration(h)*time.Hour)
		ev=append(ev,boot(uint64(i*2+1),at),unclean(uint64(i*2+2),at))
	}
	app:=[]ReliabilityEvent{}
	for i,h:=range []int{30,18,10,2} {
		e:=ce("Application Error",1000,uint64(i+1),n.Add(-time.Duration(h)*time.Hour))
		e.App,e.Module,e.Exception="demo.exe","demo.dll","c0000005"
		app=append(app,e)
	}
	return Device{ID:id,Performance:&StoredPerformance{PerformanceSnapshot{id,sourceFixture,n,samples},n},Reliability:&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,ev,false},n},Application:&StoredApplication{ApplicationSnapshot{id,sourceFixture,n,app,false},n}}
}

func earlyWarningByRule(r EarlyWarningReport,rule string)(EarlyWarningSignal,bool) {
	for _,v:=range r.Signals {if v.Rule==rule {return v,true}}
	return EarlyWarningSignal{},false
}

func TestEarlyWarningSignalsAndRetention(t *testing.T) {
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,uuid())
	r:=makeEarlyWarningReport(d,n)
	if len(r.Signals)!=4 || r.Status!="review_signals_present" || r.Capacity==nil {t.Fatal(r)}
	for _,rule:=range []string{"EW-RESTART","EW-APP"} {
		v,ok:=earlyWarningByRule(r,rule)
		if !ok || v.Recent!=3 || v.Prior!=1 || len(v.Records)!=3 {t.Fatal(v)}
	}
	original:=d
	for _,stream:=range []string{"performance","restart","application"} {d=retainEarlyWarnings(d,stream,n)}
	if len(d.EarlyWarnings)!=4 || len(original.EarlyWarnings)!=0 {t.Fatal(d.EarlyWarnings)}
	for _,stream:=range []string{"performance","restart","application"} {d=retainEarlyWarnings(d,stream,n)}
	if len(d.EarlyWarnings)!=4 {t.Fatal(d.EarlyWarnings)}
	r=makeEarlyWarningReport(d,n.Add(time.Hour))
	if r.Status!="evidence_unavailable" || len(r.Signals)!=0 || len(r.History)!=4 {t.Fatal(r)}
}

func TestEarlyWarningPressureGates(t *testing.T) {
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,uuid())
	p:=d.Performance
	p.Snapshot.Samples[3].CPU=8999
	p.Snapshot.Samples[3].RAM=8999
	r:=makeEarlyWarningReport(d,n)
	if _,ok:=earlyWarningByRule(r,"EW-CPU");ok {t.Fatal(r)}
	if _,ok:=earlyWarningByRule(r,"EW-RAM");ok {t.Fatal(r)}
	p.Snapshot.Samples=[]PerformanceSample{{n.Add(-6*time.Minute),9500,9500,8000},{n.Add(-5*time.Minute),9500,9500,8000},{n.Add(-4*time.Minute),9500,9500,8000},{n.Add(-time.Minute),9500,9500,8000},{n.Add(-30*time.Second),9500,9500,8000},{n,9500,9500,8000}}
	r=makeEarlyWarningReport(d,n)
	if _,ok:=earlyWarningByRule(r,"EW-CPU");ok {t.Fatal(r)}
}

func TestEarlyWarningRecurrenceQuality(t *testing.T) {
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,uuid())
	d.Reliability.Snapshot.Truncated=true
	d.Application.Snapshot.Events[3].Module="other.dll"
	r:=makeEarlyWarningReport(d,n)
	if _,ok:=earlyWarningByRule(r,"EW-RESTART");ok {t.Fatal(r)}
	if _,ok:=earlyWarningByRule(r,"EW-APP");ok {t.Fatal(r)}
	d.Disabled=true
	r=makeEarlyWarningReport(d,n)
	if r.Status!="device_disabled" || len(r.Signals)!=0 {t.Fatal(r)}
}

func TestEarlyWarningIngestPersistenceAndAPI(t *testing.T) {
	dir,_,srv,c,tok:=lab(t)
	out,dc,_:=device(t,dir,srv,c,tok)
	n:=time.Now().UTC()
	d:=earlyWarningFixture(n,out.DeviceID)
	status(t,dc,srv.URL+"/lab/agent/performance","",j(t,d.Performance.Snapshot),200)
	status(t,dc,srv.URL+"/lab/agent/reliability","",j(t,d.Reliability.Snapshot),200)
	status(t,dc,srv.URL+"/lab/agent/application","",j(t,d.Application.Snapshot),200)
	st,e:=loadStore(dir)
	if e!=nil || len(st.s.Devices[out.DeviceID].EarlyWarnings)!=4 {t.Fatal(e)}
	pw,e:=read(dir,"admin-password")
	if e!=nil {t.Fatal(e)}
	for _,path:=range []string{"/lab/early-warnings/","/lab/early-warnings-report/"} {
		url:=srv.URL+path+out.DeviceID
		resp,e:=c.Get(url)
		if e!=nil {t.Fatal(e)}
		resp.Body.Close()
		if resp.StatusCode!=401 {t.Fatal(resp.StatusCode)}
		req,e:=http.NewRequest("GET",url,nil)
		if e!=nil {t.Fatal(e)}
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil {t.Fatal(e)}
		if resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" {t.Fatal(resp.StatusCode)}
		if path=="/lab/early-warnings/" {
			var r EarlyWarningReport
			if json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.History)!=4 {t.Fatal(r)}
		}
		resp.Body.Close()
	}
}
