package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func appFixture(n time.Time) []byte {
	var b strings.Builder
	b.WriteString("<Events>")
	for i, v := range []struct {
		p       string
		id      int
		data    string
		channel string
	}{
		{"Application Error", 1000, `<Data Name="AppName">DemoERP.exe</Data><Data Name="ModuleName">demo.dll</Data><Data Name="ExceptionCode">C0000005</Data><Data Name="AppPath">C:\SECRET\DemoERP.exe</Data>`, "Application"},
		{"Application Error", 1000, `<Data Name="AppName">demoerp.exe</Data><Data Name="ModuleName">DEMO.DLL</Data><Data Name="ExceptionCode">0xc0000005</Data>`, "Application"},
		{"Windows Error Reporting", 1001, `<Data Name="P1">SECRET</Data>`, "Application"},
		{"Application Hang", 1002, `<Data Name="AppName">SECRET</Data>`, "Application"},
		{"Application Error", 1000, `<Data Name="AppName">C:\SECRET\bad.exe</Data><Data Name="ModuleName">demo.dll</Data><Data Name="ExceptionCode">c0000005</Data>`, "Application"},
		{"Unknown", 1000, "", "Application"}, {"Application Error", 1000, "", "System"},
	} {
		fmt.Fprintf(&b, `<Event><System><Provider Name="%s"/><EventID>%d</EventID><EventRecordID>%d</EventRecordID><TimeCreated SystemTime="%s"/><Channel>%s</Channel></System><EventData>%s</EventData></Event>`, v.p, v.id, i+1, n.Add(-time.Duration(i+1)*time.Hour).Format(time.RFC3339Nano), v.channel, v.data)
	}
	b.WriteString("</Events>")
	return []byte(b.String())
}
func applicationInput(t *testing.T, id string, now time.Time) ApplicationSnapshot {
	t.Helper()
	e, tr, err := parseChannel(appFixture(now), now, "Application", applicationKind)
	if err != nil {
		t.Fatal(err)
	}
	return ApplicationSnapshot{id, sourceFixture, now, e, tr}
}
func TestApplicationParsePrivacy(t *testing.T) {
	n := time.Now().UTC()
	s := applicationInput(t, uuid(), n)
	if len(s.Events) != 5 || s.Events[0].App != "demoerp.exe" || s.Events[1].Exception != "c0000005" || s.Events[4].App != "" {
		t.Fatalf("unexpected parse %+v", s.Events)
	}
	b := j(t, s)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "AppPath") {
		t.Fatal("private content leaked")
	}
	if validateApplication(s, n) != nil {
		t.Fatal("invalid parsed result")
	}
}
func TestApplicationReportGrouping(t *testing.T) {
	n := time.Now().UTC()
	s := applicationInput(t, uuid(), n)
	r := makeApplicationReport(s.DeviceID, &StoredApplication{s, n}, n)
	if r.CrashMarkers != 3 || r.HangMarkers != 1 || r.WERMarkers != 1 || len(r.Groups) != 1 || !r.Groups[0].Repeated || len(r.Groups[0].RecordIDs) != 2 || r.RootCause != "unknown" {
		t.Fatalf("unexpected report %+v", r)
	}
}
func TestApplicationStaleTruncatedAndMissing(t *testing.T) {
	n := time.Now().UTC()
	s := applicationInput(t, uuid(), n)
	for _, c := range []struct {
		tr  bool
		now time.Time
	}{{true, n}, {false, n.Add(time.Hour)}, {false, n.Add(-time.Second)}} {
		s.Truncated = c.tr
		r := makeApplicationReport(s.DeviceID, &StoredApplication{s, n}, c.now)
		if r.Groups[0].Repeated || r.Status == "recent_snapshot" {
			t.Fatal("unsafe pattern", r)
		}
	}
	r := makeApplicationReport(s.DeviceID, nil, n)
	if r.Status != "no_snapshot" || r.RootCause != "unknown" {
		t.Fatal(r)
	}
}
func TestApplicationNoCrossChannelOrInvalidFields(t *testing.T) {
	n := time.Now().UTC()
	s := applicationInput(t, uuid(), n)
	for _, mut := range []func(*ReliabilityEvent){func(e *ReliabilityEvent) { e.App = "C:/secret.exe" }, func(e *ReliabilityEvent) { e.Module = "" }, func(e *ReliabilityEvent) { e.Exception = "zzzzzzzz" }, func(e *ReliabilityEvent) { e.Provider = "Application Hang"; e.EventID = 1002 }, func(e *ReliabilityEvent) { e.Provider = "Microsoft-Windows-Kernel-Power"; e.EventID = 41 }, func(e *ReliabilityEvent) { x := uint32(5); e.Bugcheck = &x }} {
		copyS := s
		copyS.Events = append([]ReliabilityEvent{}, s.Events...)
		mut(&copyS.Events[0])
		if validateApplication(copyS, n) == nil {
			t.Fatal("invalid evidence accepted")
		}
	}
	sys := ReliabilitySnapshot{s.DeviceID, sourceFixture, n, []ReliabilityEvent{{Provider: "Microsoft-Windows-Kernel-Power", EventID: 41, RecordID: 1, At: n, App: "demo.exe"}}, false}
	if validateSnapshot(sys, n) == nil {
		t.Fatal("app metadata accepted in System snapshot")
	}
}
func TestApplicationDistinctGroupsAndWindow(t *testing.T) {
	n := time.Now().UTC()
	s := applicationInput(t, uuid(), n)
	s.Events[1].Exception = "c0000006"
	r := makeApplicationReport(s.DeviceID, &StoredApplication{s, n}, n)
	if len(r.Groups) != 2 || r.Groups[0].Repeated || r.Groups[1].Repeated {
		t.Fatal(r)
	}
	s.Events[1].Exception = "c0000005"
	s.Events[1].At = n.Add(-25 * time.Hour)
	r = makeApplicationReport(s.DeviceID, &StoredApplication{s, n}, n)
	if len(r.Groups) != 1 || r.Groups[0].Repeated {
		t.Fatal(r)
	}
}
func TestApplicationAuthenticationPersistence(t *testing.T) {
	dir, a, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	n := time.Now().UTC()
	in := applicationInput(t, out.DeviceID, n)
	url := s.URL + "/lab/agent/application"
	status(t, c, url, "", j(t, in), 401)
	wrong := in
	wrong.DeviceID = uuid()
	status(t, dc, url, "", j(t, wrong), 403)
	status(t, dc, url, "", j(t, in), 200)
	status(t, dc, url, "", j(t, in), 409)
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	r := makeApplicationReport(out.DeviceID, restored.s.Devices[out.DeviceID].Application, n)
	if len(r.Groups) != 1 || !r.Groups[0].Repeated {
		t.Fatal(r)
	}
	a.s.mu.Lock()
	next := clone(a.s.s)
	d := next.Devices[out.DeviceID]
	d.Disabled = true
	next.Devices[out.DeviceID] = d
	e = a.s.save(next)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	in.CollectedAt = n.Add(time.Second)
	status(t, dc, url, "", j(t, in), 403)
}
func TestApplicationAdminHTML(t *testing.T) {
	dir, _, s, c, tok := lab(t)
	out, dc, _ := device(t, dir, s, c, tok)
	in := applicationInput(t, out.DeviceID, time.Now().UTC())
	status(t, dc, s.URL+"/lab/agent/application", "", j(t, in), 200)
	pw, _ := read(dir, "admin-password")
	for _, path := range []string{"/lab/application/", "/lab/application-report/"} {
		req, _ := http.NewRequest("GET", s.URL+path+out.DeviceID, nil)
		res, e := c.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Fatal(res.StatusCode)
		}
		req.SetBasicAuth("lab-admin", string(pw))
		res, e = c.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != 200 || !strings.Contains(string(b), "demoerp.exe") || strings.Contains(string(b), "SECRET") {
			t.Fatalf("bad report %d", res.StatusCode)
		}
	}
}
func TestApplicationDuplicateFields(t *testing.T) {
	n := time.Now().UTC()
	raw := strings.Replace(string(appFixture(n)), `<Data Name="AppName">DemoERP.exe</Data>`, `<Data Name="AppName">DemoERP.exe</Data><Data Name="AppName">other.exe</Data>`, 1)
	e, _, err := parseChannel([]byte(raw), n, "Application", applicationKind)
	if err != nil || len(e) != 5 || e[0].App != "" {
		t.Fatal("duplicate signature not suppressed", err)
	}
	var ev ReliabilityEvent
	if json.Unmarshal([]byte(`{"provider":"Application Error","event_id":1000,"record_id":1,"at":"2026-12-04T00:00:00Z","app":"a.exe","app":"b.exe"}`), &ev) == nil {
		t.Fatal("duplicate JSON field accepted")
	}
}

func TestCollectorOutputCap(t *testing.T) {
	var b cappedOutput
	if _, err := io.Copy(&b, strings.NewReader(strings.Repeat("x", xmlLimit+1))); err == nil {
		t.Fatal("collector cap bypassed")
	}
	if b.buf.Len() > xmlLimit {
		t.Fatal("collector exceeded cap")
	}
	var exact cappedOutput
	if n, err := io.Copy(&exact, strings.NewReader(strings.Repeat("x", xmlLimit))); err != nil || n != xmlLimit {
		t.Fatal("exact limit rejected", n, err)
	}
	if _, err := exact.Write([]byte("x")); err == nil {
		t.Fatal("additional byte accepted")
	}
}
