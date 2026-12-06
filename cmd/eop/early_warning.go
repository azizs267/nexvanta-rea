package main

import (
	"html/template"
	"net/http"
	"sort"
	"time"
)

const earlyWarningThreshold = 9000
const earlyWarningMinSamples = 6
const earlyWarningMinSpan = 5*time.Minute
const earlyWarningMaxGap = 2*time.Minute
const earlyWarningRecordLimit = 8 // four rules, at most two source classes each

type EarlyWarningSignal struct {
	Rule string `json:"rule"`
	SourceClass string `json:"source_class"`
	At time.Time `json:"evidence_at"`
	WindowStart time.Time `json:"window_start"`
	Recent int `json:"recent_observations"`
	Prior int `json:"prior_observations,omitempty"`
	Records []uint64 `json:"recent_record_ids,omitempty"`
	Recommendation string `json:"recommendation"`
}

type EarlyWarningRecord struct {
	Opening EarlyWarningSignal `json:"opening_signal"`
	Latest EarlyWarningSignal `json:"last_qualifying_signal"`
	OpenedAt time.Time `json:"opened_at"`
}

type EarlyWarningReport struct {
	DeviceID string `json:"device_id"`
	AsOf time.Time `json:"as_of"`
	Status string `json:"status"`
	Coverage []UnifiedDiagnosticCoverage `json:"coverage"`
	Signals []EarlyWarningSignal `json:"current_signals"`
	History []EarlyWarningRecord `json:"latched_review_records"`
	Capacity *CapacityReport `json:"existing_capacity_forecast,omitempty"`
	Limitation string `json:"limitation"`
}

// Consecutive high samples ending at the freshest sample. No interpolation
// across gaps; a single spike does not qualify.
func pressureRun(samples []PerformanceSample, value func(PerformanceSample)int)(int,time.Time) {
	if len(samples)==0 { return 0,time.Time{} }
	last:=samples[len(samples)-1]
	count:=0
	start:=last.At
	for i:=len(samples)-1;i>=0;i-- {
		p:=samples[i]
		if value(p)<earlyWarningThreshold || start.Sub(p.At)>earlyWarningMaxGap || last.At.Sub(p.At)>10*time.Minute { break }
		count++
		start=p.At
	}
	if count<earlyWarningMinSamples || last.At.Sub(start)<earlyWarningMinSpan { return 0,time.Time{} }
	return count,start
}

func earlyWarningSignals(d Device,now time.Time) ([]EarlyWarningSignal,[]UnifiedDiagnosticCoverage,*CapacityReport) {
	out:=[]EarlyWarningSignal{}
	coverage:=[]UnifiedDiagnosticCoverage{}
	if d.Disabled { return out,coverage,nil }
	q:=managementDeviceCoverage(d,now)
	for i,name:=range []string{"performance","system","application","inventory","drivers","software"} {
		coverage=append(coverage,UnifiedDiagnosticCoverage{name,q[i]})
	}
	eligible:=func(i int)bool{return q[i]=="native" || q[i]=="synthetic"}
	var capacity *CapacityReport
	if eligible(0) {
		p:=d.Performance.Snapshot
		for _,x:=range []struct{rule string;value func(PerformanceSample)int;next string}{
			{"EW-CPU",func(s PerformanceSample)int{return s.CPU},"Review sustained CPU load, process attribution and workload scheduling."},
			{"EW-RAM",func(s PerformanceSample)int{return s.RAM},"Review memory pressure, committed memory and process-level evidence."},
		} {
			if count,start:=pressureRun(p.Samples,x.value);count>0 {
				out=append(out,EarlyWarningSignal{Rule:x.rule,SourceClass:q[0],At:p.Samples[len(p.Samples)-1].At,WindowStart:start,Recent:count,Recommendation:x.next})
			}
		}
		v:=capacityForecast(d.ID,d.Performance,d.CapacityHistory,now)
		capacity=&v
	}
	// Adjacent equal 24h windows in a single bounded snapshot. Counts are
	// observed markers/candidates, not a measured change in actual failure rate.
	if eligible(1) {
		s:=d.Reliability.Snapshot
		c:=correlateBoots(s.Events,s.CollectedAt,now,false)
		earlier,recent:=0,0
		ids:=[]uint64{}
		valid:=c.Status=="candidate_associations" && len(c.Unassigned)==0
		start:=s.CollectedAt.Add(-24*time.Hour)
		for _,b:=range c.Candidates {
			if b.Classification=="ambiguous_boot_anchors" || b.Classification=="conflicting_restart_evidence" { valid=false }
			if b.Classification!="bugcheck_associated" && b.Classification!="unclean_associated" { continue }
			if b.At.After(s.CollectedAt) || b.At.Before(s.CollectedAt.Add(-48*time.Hour)) { continue }
			if b.At.Before(start) { earlier++ } else { recent++;ids=append(ids,b.BootRecords...) }
		}
		if valid && recent>=3 && recent>=earlier+2 && recent>=2*earlier {
			out=append(out,EarlyWarningSignal{Rule:"EW-RESTART",SourceClass:q[1],At:s.CollectedAt,WindowStart:start,Recent:recent,Prior:earlier,Records:ids,Recommendation:"Review increasing unexpected boot candidates, confirm distinct sessions and investigate bugcheck, power and thermal evidence."})
		}
	}
	if eligible(2) {
		s:=d.Application.Snapshot
		start:=s.CollectedAt.Add(-24*time.Hour)
		type counts struct{prior int;recent []uint64}
		groups:=map[[3]string]*counts{}
		for _,e:=range orderedEvents(s.Events) {
			if applicationKind(e.Provider,e.EventID)!="crash_marker" || e.App=="" || e.Module=="" || e.Exception=="" || e.At.After(s.CollectedAt) || e.At.Before(s.CollectedAt.Add(-48*time.Hour)) { continue }
			k:=[3]string{e.App,e.Module,e.Exception}
			g:=groups[k];if g==nil {g=&counts{};groups[k]=g}
			if e.At.Before(start) {g.prior++} else {g.recent=append(g.recent,e.RecordID)}
		}
		// One representative qualifying group per device/source, selected by
		// largest recent count then smallest first recent record ID.
		var best *counts
		for _,g:=range groups {
			n:=len(g.recent)
			if n<3 || n<g.prior+2 || n<2*g.prior { continue }
			if best==nil || n>len(best.recent) || (n==len(best.recent) && g.recent[0]<best.recent[0]) { best=g }
		}
		if best!=nil {out=append(out,EarlyWarningSignal{Rule:"EW-APP",SourceClass:q[2],At:s.CollectedAt,WindowStart:start,Recent:len(best.recent),Prior:best.prior,Records:best.recent,Recommendation:"Review recurring application fault records, verify independent failures and compare build and dependency history."})}
	}
	return out,coverage,capacity
}

// Only the accepted stream may write its corresponding record. Copy on
// write, bounded by rule/source; no automatic clear or duplicate outbox alert.
func retainEarlyWarnings(d Device,stream string,now time.Time) Device {
	signals,_,_:=earlyWarningSignals(d,now)
	for _,v:=range signals {
		if (stream=="performance" && (v.Rule=="EW-CPU" || v.Rule=="EW-RAM")) || (stream=="restart" && v.Rule=="EW-RESTART") || (stream=="application" && v.Rule=="EW-APP") {
			d=proposeMaintenance(d,v,now)
			i:=-1
			for j,h:=range d.EarlyWarnings {if h.Opening.Rule==v.Rule && h.Opening.SourceClass==v.SourceClass {i=j;break}}
			if i>=0 {
				if !v.At.After(d.EarlyWarnings[i].Latest.At) {continue}
				d.EarlyWarnings=append([]EarlyWarningRecord(nil),d.EarlyWarnings...)
				d.EarlyWarnings[i].Latest=v
			} else if len(d.EarlyWarnings)<earlyWarningRecordLimit {
				d.EarlyWarnings=append(append([]EarlyWarningRecord(nil),d.EarlyWarnings...),EarlyWarningRecord{Opening:v,Latest:v,OpenedAt:now})
			}
		}
	}
	return d
}

func makeEarlyWarningReport(d Device,now time.Time) EarlyWarningReport {
	signals,coverage,capacity:=earlyWarningSignals(d,now)
	r:=EarlyWarningReport{DeviceID:d.ID,AsOf:now,Status:"no_current_signal_not_health",Coverage:coverage,Signals:signals,History:append([]EarlyWarningRecord{},d.EarlyWarnings...),Capacity:capacity,Limitation:"Provisional deterministic review signals, not failure probabilities or guaranteed predictions. CPU/RAM: at least six consecutive samples at or above 90%, spanning at least five minutes, no gap over two minutes, within ten minutes. Recurrence: recent 24-hour observed count at least three, at least two more and at least twice the prior 24-hour count; bounded logs do not establish actual failure rates. Source labels are asserted. Existing conditional capacity estimate is reused; no duplicate capacity incident. Latched records are historical, not automatically closed; no new notification delivery or automated remediation."}
	if d.Disabled {r.Status="device_disabled";r.History=[]EarlyWarningRecord{};return r}
	if len(signals)>0 || (capacity!=nil && capacity.Warning) {r.Status="review_signals_present"} else {
		eligible:=false
		for _,v:=range coverage {if (v.Stream=="performance" || v.Stream=="system" || v.Stream=="application") && (v.Status=="native" || v.Status=="synthetic") {eligible=true}}
		if !eligible {r.Status="evidence_unavailable"}
	}
	sort.Slice(r.History,func(i,j int)bool{a,b:=r.History[i].Opening,r.History[j].Opening;if a.Rule!=b.Rule{return a.Rule<b.Rule};return a.SourceClass<b.SourceClass})
	return r
}

func (a *app) readEarlyWarnings(w http.ResponseWriter,r *http.Request)(EarlyWarningReport,bool) {
	if !a.admin(w,r) {return EarlyWarningReport{},false}
	a.s.mu.Lock()
	id:=r.PathValue("id")
	d,ok:=a.s.s.Devices[id]
	if !ok || d.ID!=id {a.s.mu.Unlock();fail(w,404,"device not found");return EarlyWarningReport{},false}
	out:=makeEarlyWarningReport(d,time.Now().UTC())
	a.s.mu.Unlock()
	return out,true
}
func (a *app) getEarlyWarnings(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readEarlyWarnings(w,r);ok {jsonOut(w,200,out)}
}
var earlyWarningTemplate=template.Must(template.New("early-warning").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><title>Endpoint early warning review</title><style>body{font:16px system-ui;max-width:1000px;margin:2rem auto;padding:1rem;color:#172337}p{line-height:1.5}article{border-top:1px solid #ddd;padding:1rem 0}</style><a href="/">Endpoints</a> · <a href="/lab/unified-diagnostics-report/{{.DeviceID}}">Diagnostics</a> · <a href="/lab/maintenance-report/{{.DeviceID}}">Maintenance tasks</a> · <a href="/lab/early-warnings/{{.DeviceID}}">JSON</a><h1>Endpoint early warning review</h1><p>{{.DeviceID}} · {{.AsOf}} · {{.Status}}</p><p>{{.Limitation}}</p><h2>Coverage</h2>{{range .Coverage}}<p>{{.Stream}} · {{.Status}}</p>{{end}}<h2>Current signals</h2>{{range .Signals}}<article><h3>{{.Rule}} · {{.SourceClass}}</h3><p>{{.WindowStart}} to {{.At}} · Observations {{.Recent}} · Prior count (recurrence only) {{.Prior}}</p><p>Recent record IDs {{.Records}}</p><p>{{.Recommendation}}</p></article>{{else}}<p>No current qualifying signals; not proof of health.</p>{{end}}{{with .Capacity}}<h2>Existing capacity estimate</h2><p>{{.Status}} · {{.Reason}}</p>{{end}}<h2>Latched review records</h2>{{range .History}}<p>{{.Opening.Rule}} · {{.Opening.SourceClass}} · Opened {{.OpenedAt}} · Last qualifying {{.Latest.At}}</p>{{else}}<p>No retained early warning record.</p>{{end}}</html>`))
func (a *app) earlyWarningPage(w http.ResponseWriter,r *http.Request) {
	if out,ok:=a.readEarlyWarnings(w,r);ok {w.Header().Set("Content-Type","text/html; charset=utf-8");_ = earlyWarningTemplate.Execute(w,out)}
}
