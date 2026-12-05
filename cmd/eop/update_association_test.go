package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

var updateQ = UpdateQuery{cohortQ, "1", "2"}

func updateDevice(now time.Time, source, version string, affected bool) Device {
	d := cohortDevice(now, source, version, affected)
	at := now.Add(-8 * time.Hour)
	d.PreviousSoftware = &StoredSoftware{Snapshot: SoftwareSnapshot{DeviceID: d.ID, Source: d.Software.Snapshot.Source, CollectedAt: at, Complete: true, Software: []SoftwareTuple{{cohortQ.Name, cohortQ.Publisher, "1"}}}, ReceivedAt: at}
	return d
}

func TestUpdateAssociationComparison(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 4; i++ {
		cohortPut(m, updateDevice(n, "synthetic", "2", i < 3))
		cohortPut(m, updateDevice(n, "synthetic", "1", i == 0))
	}
	r := makeUpdateReport(m, updateQ, n)
	if r.Status != "descriptive_association_observed" || len(r.Groups) != 1 || !r.Groups[0].Association || r.Groups[0].Changed != (UpdateCounts{Reporting:4, WindowMarker:3, WindowOnly:3}) || r.Groups[0].Stable.WindowOnly != 1 || r.Coverage.Changed != 4 || r.Coverage.Stable != 4 {
		t.Fatalf("%+v", r)
	}
}

func TestUpdateEarlierEvidenceNotNewOnset(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 3; i++ {
		d := updateDevice(n, "synthetic", "2", true)
		e := d.Application.Snapshot.Events[0]
		e.RecordID = 10
		e.At = n.Add(-3*time.Hour)
		d.Application.Snapshot.Events = append(d.Application.Snapshot.Events, e)
		cohortPut(m, d)
		cohortPut(m, updateDevice(n, "synthetic", "1", false))
	}
	r := makeUpdateReport(m, updateQ, n)
	if r.Status != "comparison_available" || len(r.Groups) != 1 || r.Groups[0].Association || r.Groups[0].Changed.Earlier != 3 || r.Groups[0].Changed.WindowMarker != 3 || r.Groups[0].Changed.WindowOnly != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestUpdateSourceAndCapacitySeparation(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for i := 0; i < 3; i++ {
		cohortPut(m, updateDevice(n, "native", "2", true))
		cohortPut(m, updateDevice(n, "synthetic", "1", false))
		d := updateDevice(n, "native", "1", false)
		d.Inventory.Snapshot.VisibleLogicalCPUs = 4
		cohortPut(m, d)
	}
	r := makeUpdateReport(m, updateQ, n)
	if r.Status != "insufficient_comparison" || len(r.Groups) != 3 { t.Fatal(r) }
	for _, g := range r.Groups {
		if g.Association || g.Comparable { t.Fatal(g) }
	}
}

func TestUpdateEvidenceExclusions(t *testing.T) {
	n := time.Now().UTC()
	m := map[string]Device{}
	for _, kind := range []string{"disabled","missing","incomplete","mixed","stale","late","reversed","truncated","ambiguous","other","wrong_identity","future_receipt"} {
		d := updateDevice(n, "synthetic", "2", true)
		switch kind {
		case "disabled": d.Disabled = true
		case "missing": d.PreviousSoftware = nil
		case "incomplete": d.PreviousSoftware.Snapshot.Complete = false
		case "mixed": d.PreviousSoftware.Snapshot.Source = softwareWindows
		case "stale": d.PreviousSoftware.Snapshot.CollectedAt = n.Add(-25*time.Hour); d.PreviousSoftware.ReceivedAt = d.PreviousSoftware.Snapshot.CollectedAt
		case "late": d.Software.Snapshot.CollectedAt = n.Add(-30*time.Minute); d.Software.ReceivedAt = d.Software.Snapshot.CollectedAt
		case "reversed": d.PreviousSoftware.Snapshot.CollectedAt = n.Add(-90*time.Minute); d.PreviousSoftware.ReceivedAt = d.PreviousSoftware.Snapshot.CollectedAt
		case "truncated": d.Application.Snapshot.Truncated = true
		case "ambiguous": d.Software.Snapshot.Software = append(d.Software.Snapshot.Software, SoftwareTuple{cohortQ.Name,cohortQ.Publisher,"1"})
		case "other": d.Software.Snapshot.Software[0].Version = "3"
		case "wrong_identity": d.PreviousSoftware.Snapshot.DeviceID = uuid()
		case "future_receipt": d.Application.ReceivedAt = n.Add(time.Second)
		}
		cohortPut(m, d)
	}
	r := makeUpdateReport(m, updateQ, n)
	if len(r.Groups) != 0 || r.Coverage.Disabled != 1 || r.Coverage.Missing != 1 || r.Coverage.OtherPair != 2 || r.Coverage.Excluded != 8 { t.Fatal(r) }
}

func TestUpdateQueryAndBounds(t *testing.T) {
	raw := cohortURL()+"&from=1&to=2"
	if q,e := parseUpdateQuery(raw); e != nil || q != updateQ { t.Fatal(q,e) }
	for _, x := range []string{cohortURL(),raw+"&from=3",raw+"&other=1",cohortURL()+"&from=1&to=1",cohortURL()+"&from=&to=2"} {
		if _,e:=parseUpdateQuery(x);e==nil { t.Fatal("invalid query accepted",x) }
	}
	n:=time.Now().UTC()
	m:=map[string]Device{}
	for i:=0;i<cohortMaxGroups+1;i++ {
		d:=updateDevice(n,"synthetic","2",true)
		d.Inventory.Snapshot.VisibleLogicalCPUs=i+1
		cohortPut(m,d)
	}
	r:=makeUpdateReport(m,updateQ,n)
	if r.TotalGroups!=cohortMaxGroups+1 || len(r.Groups)!=cohortMaxGroups || r.Groups[0].CPUs!=1 { t.Fatal(r) }
	for i:=0;i<=cohortMaxDevices;i++ { id:=uuid();m[id]=Device{ID:id} }
	if makeUpdateReport(m,updateQ,n).Status!="scan_limit_exceeded" { t.Fatal("scan cap") }
}

func TestUpdateAdminRoute(t *testing.T) {
	dir,a,s,c,_:=lab(t)
	a.s.mu.Lock()
	cohortPut(a.s.s.Devices,updateDevice(time.Now().UTC(),"synthetic","2",true))
	a.s.mu.Unlock()
	u:=s.URL+"/lab/update-associations?"+cohortURL()+"&from=1&to=2"
	resp,e:=c.Get(u)
	if e!=nil { t.Fatal(e) }
	resp.Body.Close()
	if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	req,_:=http.NewRequest("GET",u,nil)
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e=c.Do(req)
	if e!=nil { t.Fatal(e) }
	defer resp.Body.Close()
	var r UpdateReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Groups)!=1 || r.Groups[0].Changed.WindowMarker!=1 || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,r) }
	req,_=http.NewRequest("GET",s.URL+"/lab/update-associations",nil)
	req.SetBasicAuth("lab-admin",string(pw))
	bad,e:=c.Do(req)
	if e!=nil { t.Fatal(e) }
	bad.Body.Close()
	if bad.StatusCode!=400 { t.Fatal(bad.StatusCode) }
}
