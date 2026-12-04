package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"
)

func TestLifecycleTransitions(t *testing.T) {
	now := time.Now().UTC()
	original := DiagnosticIncident{Status: "open", OpenedAt: now, RootCause: "unknown"}
	v := original
	for i, action := range []string{"acknowledge", "investigate", "record_action", "resume_investigation", "record_action", "close_unverified"} {
		got, code := transitionLifecycle(v, LifecycleRequest{i, action, "synthetic operator note"}, now.Add(time.Duration(i)*time.Second))
		if code != 200 || got.Revision != i+1 || len(got.Lifecycle) != i+1 || got.Lifecycle[i].Actor != "lab-admin" {
			t.Fatal(action, got, code)
		}
		v = got
	}
	if v.Status != "closed_unverified" || v.ClosedAt == nil || v.RootCause != "unknown" || original.Revision != 0 || original.Status != "open" {
		t.Fatal(v, original)
	}
	if _, code := transitionLifecycle(v, LifecycleRequest{v.Revision, "acknowledge", "note"}, now.Add(time.Hour)); code != 409 {
		t.Fatal(code)
	}
}
func TestLifecycleRejectInvalid(t *testing.T) {
	n := time.Now().UTC()
	v := DiagnosticIncident{Status: "open", OpenedAt: n}
	for _, x := range []struct {
		r    LifecycleRequest
		want int
	}{
		{LifecycleRequest{1, "acknowledge", "note"}, 409}, {LifecycleRequest{0, "close_unverified", "note"}, 409}, {LifecycleRequest{0, "verify_fix", "note"}, 400}, {LifecycleRequest{0, "acknowledge", " "}, 400}, {LifecycleRequest{0, "acknowledge", "bad\ntext"}, 400}, {LifecycleRequest{-1, "acknowledge", "note"}, 400},
	} {
		if _, code := transitionLifecycle(v, x.r, n); code != x.want {
			t.Fatal(x, code)
		}
	}
	v.Lifecycle = make([]LifecycleEntry, lifecycleLimit)
	if _, code := transitionLifecycle(v, LifecycleRequest{0, "acknowledge", "note"}, n); code != 409 {
		t.Fatal(code)
	}
}
func TestLifecycleAuthenticatedPersistence(t *testing.T) {
	dir, _, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	n := time.Now().UTC()
	status(t, dc, s.URL+"/lab/agent/reliability", "", j(t, repeatedRestart(out.DeviceID, n)), 200)
	st, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	v := st.s.Devices[out.DeviceID].DiagnosticIncidents[0]
	url := s.URL + "/lab/diagnostic-incidents/" + out.DeviceID + "/" + v.ID + "/lifecycle"
	pw, e := read(dir, "admin-password")
	if e != nil {
		t.Fatal(e)
	}
	call := func(body []byte, auth bool, origin string, want int) DiagnosticIncident {
		t.Helper()
		r, _ := http.NewRequest("POST", url, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if auth {
			r.SetBasicAuth("lab-admin", string(pw))
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		resp, e := c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("want %d got %d %s", want, resp.StatusCode, b)
		}
		var got DiagnosticIncident
		if want == 200 {
			if e = json.Unmarshal(b, &got); e != nil {
				t.Fatal(e)
			}
		}
		return got
	}
	req := j(t, LifecycleRequest{0, "acknowledge", "review started"})
	call(req, false, "", 401)
	call(req, true, "https://example.invalid", 403)
	call([]byte(`{"expected_revision":0,"expected_revision":1,"action":"acknowledge","note":"duplicate"}`), true, "", 400)
	got := call(req, true, "", 200)
	if got.Status != "acknowledged" {
		t.Fatal(got)
	}
	call(req, true, "", 409)
	for i, action := range []string{"investigate", "record_action", "close_unverified"} {
		got = call(j(t, LifecycleRequest{i + 1, action, "synthetic review"}), true, "", 200)
	}
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	v = restored.s.Devices[out.DeviceID].DiagnosticIncidents[0]
	if v.Status != "closed_unverified" || v.Revision != 4 || len(v.Lifecycle) != 4 || len(v.Evidence) != 5 || len(restored.s.Notifications) != 1 {
		t.Fatal(v)
	}
}
func TestLifecycleNewEpisode(t *testing.T) {
	n := time.Now().UTC()
	id := uuid()
	r := repeatedRestart(id, n)
	d := Device{ID: id, Reliability: &StoredReliability{r, n}}
	s := State{}
	if e := evaluateDiagnosticIncident(&s, &d, "restart", n); e != nil {
		t.Fatal(e)
	}
	original := d.DiagnosticIncidents[0]
	v := original
	for i, a := range []string{"acknowledge", "investigate", "record_action", "close_unverified"} {
		var code int
		v, code = transitionLifecycle(v, LifecycleRequest{i, a, "test"}, n)
		if code != 200 {
			t.Fatal(code)
		}
	}
	d.DiagnosticIncidents[0] = v
	r.CollectedAt = n.Add(time.Second)
	d.Reliability = &StoredReliability{r, r.CollectedAt}
	if e := evaluateDiagnosticIncident(&s, &d, "restart", r.CollectedAt); e != nil || len(d.DiagnosticIncidents) != 1 {
		t.Fatal("old evidence recreated", e)
	}
	later := n.Add(5 * time.Hour)
	r = repeatedRestart(id, later)
	d.Reliability = &StoredReliability{r, later}
	if e := evaluateDiagnosticIncident(&s, &d, "restart", later); e != nil || len(d.DiagnosticIncidents) != 2 || len(s.Notifications) != 2 {
		t.Fatal("new episode", e)
	}
	if d.DiagnosticIncidents[1].ID == original.ID || d.DiagnosticIncidents[0].Status != "closed_unverified" {
		t.Fatal(d.DiagnosticIncidents)
	}
}
