package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lab(t *testing.T) (string, *app, *httptest.Server, *http.Client, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lab")
	if e := initLab(dir); e != nil {
		t.Fatal(e)
	}
	a, tc, e := newApp(dir)
	if e != nil {
		t.Fatal(e)
	}
	s := httptest.NewUnstartedServer(a.routes())
	s.TLS = tc
	s.StartTLS()
	t.Cleanup(s.Close)
	c, e := client(dir, nil)
	if e != nil {
		t.Fatal(e)
	}
	token, e := read(dir, "enrollment-token")
	if e != nil {
		t.Fatal(e)
	}
	return dir, a, s, c, string(token)
}
func status(t *testing.T, c *http.Client, url, token string, body []byte, want int) {
	t.Helper()
	r, e := http.NewRequest("POST", url, bytes.NewReader(body))
	if e != nil {
		t.Fatal(e)
	}
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	res, e := c.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	if res.StatusCode != want {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("want %d got %d: %s", want, res.StatusCode, b)
	}
}
func j(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func device(t *testing.T, dir string, s *httptest.Server, c *http.Client, token string) (Credential, *http.Client, Enrollment) {
	t.Helper()
	in, k, e := enrollment(token)
	if e != nil {
		t.Fatal(e)
	}
	var out Credential
	if e = post(c, s.URL+"/agent/v1/enroll", token, in, &out, 201); e != nil {
		t.Fatal(e)
	}
	kp, e := keyPEM(k)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := tls.X509KeyPair([]byte(out.Cert), kp)
	if e != nil {
		t.Fatal(e)
	}
	dc, e := client(dir, &cert)
	if e != nil {
		t.Fatal(e)
	}
	return out, dc, in
}
func beat(id string) Heartbeat { return Heartbeat{id, uuid(), version, []string{"heartbeat"}, 0, 0} }
func TestEnrollmentHeartbeatPersistence(t *testing.T) {
	dir, a, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	if a.views()[0].Presence != "unknown" {
		t.Fatal("unseen device marked online")
	}
	var p Presence
	if e := post(dc, s.URL+"/agent/v1/heartbeat", "", beat(out.DeviceID), &p, 200); e != nil {
		t.Fatal(e)
	}
	if p.DeviceID != out.DeviceID || p.Received.IsZero() {
		t.Fatal("bad presence")
	}
	restored, e := loadStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.s.Devices) != 1 || restored.s.Devices[out.DeviceID].LastSeen == nil || restored.s.TokenHash != "" {
		t.Fatal("not persisted")
	}
	if a.views()[0].Presence != "online" {
		t.Fatal("not online")
	}
}
func TestEnrollmentRejectsBadTokenProofReuse(t *testing.T) {
	dir, _, s, c, token := lab(t)
	bad := secret()
	in, _, _ := enrollment(bad)
	status(t, c, s.URL+"/agent/v1/enroll", bad, j(t, in), 401)
	in, _, _ = enrollment(token)
	in.Proof = "bad"
	status(t, c, s.URL+"/agent/v1/enroll", token, j(t, in), 403)
	_, _, good := device(t, dir, s, c, token)
	status(t, c, s.URL+"/agent/v1/enroll", token, j(t, good), 401)
}
func TestHeartbeatRequiresMatchingCertificate(t *testing.T) {
	dir, _, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	status(t, c, s.URL+"/agent/v1/heartbeat", "", j(t, beat(out.DeviceID)), 401)
	status(t, dc, s.URL+"/agent/v1/heartbeat", "", j(t, beat(uuid())), 403)
}
func TestDisabledDeviceAndUnregisteredCertificate(t *testing.T) {
	dir, a, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	a.s.mu.Lock()
	n := clone(a.s.s)
	d := n.Devices[out.DeviceID]
	d.Disabled = true
	n.Devices[out.DeviceID] = d
	e := a.s.save(n)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	status(t, dc, s.URL+"/agent/v1/heartbeat", "", j(t, beat(out.DeviceID)), 403)
	a.s.mu.Lock()
	n = clone(a.s.s)
	d = n.Devices[out.DeviceID]
	d.Disabled = false
	n.Devices[out.DeviceID] = d
	e = a.s.save(n)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	pub, k, _ := ed25519.GenerateKey(rand.Reader)
	der, e := leaf(a.ca, a.key, pub, out.DeviceID, false)
	if e != nil {
		t.Fatal(e)
	}
	kp, _ := keyPEM(k)
	cc, e := tls.X509KeyPair(certPEM(der), kp)
	if e != nil {
		t.Fatal(e)
	}
	other, e := client(dir, &cc)
	if e != nil {
		t.Fatal(e)
	}
	status(t, other, s.URL+"/agent/v1/heartbeat", "", j(t, beat(out.DeviceID)), 403)
}
func TestInvalidBodies(t *testing.T) {
	dir, _, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	u := s.URL + "/agent/v1/heartbeat"
	status(t, dc, u, "", []byte("{"), 400)
	status(t, dc, u, "", []byte(`{"tenant_id":"foreign"}`), 400)
	status(t, dc, u, "", []byte(strings.Repeat("x", maxBody+1)), 413)
	h := beat(out.DeviceID)
	h.BootID = "bad"
	status(t, dc, u, "", j(t, h), 422)
}
func TestAdminDashboardSeparateAuth(t *testing.T) {
	dir, _, s, c, token := lab(t)
	_, dc, _ := device(t, dir, s, c, token)
	for _, cl := range []*http.Client{c, dc} {
		r, e := cl.Get(s.URL + "/lab/assets")
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 401 {
			t.Fatal("unauthorized view")
		}
	}
	pw, _ := read(dir, "admin-password")
	r, _ := http.NewRequest("GET", s.URL+"/", nil)
	r.SetBasicAuth("lab-admin", string(pw))
	res, e := c.Do(r)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Contains(b, []byte("Endpoint presence")) {
		t.Fatal("missing dashboard")
	}
}
func TestStaleAndDisabledPresence(t *testing.T) {
	dir, a, s, c, token := lab(t)
	out, _, _ := device(t, dir, s, c, token)
	a.s.mu.Lock()
	n := clone(a.s.s)
	d := n.Devices[out.DeviceID]
	old := time.Now().Add(-2 * time.Minute)
	d.LastSeen = &old
	n.Devices[out.DeviceID] = d
	e := a.s.save(n)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	if a.views()[0].Presence != "stale" {
		t.Fatal("stale misclassified")
	}
}
func TestUntrustedServerRejected(t *testing.T) {
	dir, _, s, _, _ := lab(t)
	other := filepath.Join(t.TempDir(), "other")
	if e := initLab(other); e != nil {
		t.Fatal(e)
	}
	c, e := client(other, nil)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := c.Get(s.URL); e == nil {
		r.Body.Close()
		t.Fatal("untrusted CA accepted")
	}
	_ = dir
}
func TestExpiredEnrollment(t *testing.T) {
	_, a, s, c, token := lab(t)
	a.s.mu.Lock()
	n := clone(a.s.s)
	n.TokenExpires = time.Now().Add(-time.Second)
	e := a.s.save(n)
	a.s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	in, _, _ := enrollment(token)
	status(t, c, s.URL+"/agent/v1/enroll", token, j(t, in), 401)
}
func TestExpiredCertificate(t *testing.T) {
	dir, a, s, _, _ := lab(t)
	pub, k, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	tmpl := &x509.Certificate{SerialNumber: serial(), NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(-time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, e := x509.CreateCertificate(rand.Reader, tmpl, a.ca, pub, a.key)
	if e != nil {
		t.Fatal(e)
	}
	kp, _ := keyPEM(k)
	cc, e := tls.X509KeyPair(certPEM(der), kp)
	if e != nil {
		t.Fatal(e)
	}
	c, e := client(dir, &cc)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := c.Get(s.URL + "/lab/assets"); e == nil {
		r.Body.Close()
		t.Fatal("expired cert accepted")
	}
}
func TestPersistenceFailureDoesNotConsumeToken(t *testing.T) {
	_, a, s, c, token := lab(t)
	a.s.mu.Lock()
	a.s.dir = filepath.Join(t.TempDir(), "missing")
	a.s.mu.Unlock()
	in, _, _ := enrollment(token)
	status(t, c, s.URL+"/agent/v1/enroll", token, j(t, in), 503)
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	if a.s.s.TokenHash == "" || len(a.s.s.Devices) != 0 {
		t.Fatal("unpersisted transaction published")
	}
}
func TestInitDoesNotOverwrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lab")
	if e := initLab(dir); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	if e := initLab(dir); e == nil {
		t.Fatal("overwrote lab")
	}
	after, _ := os.ReadFile(filepath.Join(dir, "state.json"))
	if !bytes.Equal(b, after) {
		t.Fatal("state changed")
	}
}

func TestMissingNullDuplicateFields(t *testing.T) {
	dir, _, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	u := s.URL + "/agent/v1/heartbeat"
	b := j(t, beat(out.DeviceID))
	status(t, dc, u, "", bytes.Replace(b, []byte(`,"spool_depth":0`), nil, 1), 400)
	status(t, dc, u, "", bytes.Replace(b, []byte(`"spool_depth":0`), []byte(`"spool_depth":null`), 1), 400)
	status(t, dc, u, "", bytes.Replace(b, []byte(`"spool_depth":0`), []byte(`"spool_depth":0,"spool_depth":0`), 1), 400)
}
