package ingestion

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"eop.local/s1lab/internal/storage"
)

const key="00000000-0000-0000-0000-000000000099"

type inboxFunc func(context.Context,[32]byte,storage.Submission)(storage.Receipt,error)
func (f inboxFunc) AcceptCertificate(c context.Context,d [32]byte,s storage.Submission)(storage.Receipt,error){return f(c,d,s)}

type stateError string
func (e stateError) Error()string{return "private database detail"}
func (e stateError) SQLState()string{return string(e)}

func request(body string)*http.Request {
	r:=httptest.NewRequest("POST","https://localhost/lab/v2/telemetry",strings.NewReader(body))
	r.Header.Set("Content-Type","application/json")
	r.Header.Set("X-Submission-ID",key)
	r.Header.Set("X-Telemetry-Stream","performance")
	r.Header.Set("X-Collected-At",time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano))
	c:=&x509.Certificate{Raw:[]byte("test certificate"),NotBefore:time.Now().Add(-time.Hour),NotAfter:time.Now().Add(time.Hour)}
	r.TLS=&tls.ConnectionState{PeerCertificates:[]*x509.Certificate{c},VerifiedChains:[][]*x509.Certificate{{c}}}
	return r
}

func TestAdmissionReceiptAndRejection(t *testing.T) {
	calls:=0
	h:=New(inboxFunc(func(_ context.Context,f [32]byte,s storage.Submission)(storage.Receipt,error){
		calls++
		if f!=sha256.Sum256([]byte("test certificate")) || s.ID!=key || s.Stream!="performance" || string(s.Payload)!="{\"cpu\":42}" {t.Fatal(f,s)}
		return storage.Receipt{ID:key,AcceptedAt:time.Now().UTC(),Duplicate:calls>1},nil
	}))
	for _,tc:=range []struct{body string;mutate func(*http.Request);status int}{
		{`{"cpu":42}`,nil,201},
		{`{"cpu":42}`,nil,200},
		{`{"cpu":42}`,func(r *http.Request){r.TLS=nil},401},
		{`{"cpu":42}`,func(r *http.Request){r.Header.Add("X-Submission-ID",key)},422},
		{`{"cpu":42}`,func(r *http.Request){r.Header.Set("X-Telemetry-Stream","other")},422},
		{`{"device_id":"fake"}`,nil,422},
		{`{"nested":{"a":1,"a":2}}`,nil,422},
		{`[]`,nil,422},
		{`{} {}`,nil,422},
		{strings.Repeat("x",storage.MaxPayload+1),nil,413},
	} {
		r:=request(tc.body);if tc.mutate!=nil {tc.mutate(r)}
		w:=httptest.NewRecorder();h.ServeHTTP(w,r)
		if w.Code!=tc.status || w.Header().Get("Cache-Control")!="no-store" {t.Fatal(tc.status,w.Code,w.Body.String())}
		if w.Code==201 || w.Code==200 {var out map[string]any;if json.Unmarshal(w.Body.Bytes(),&out)!=nil || out["status"]!="accepted_not_processed" {t.Fatal(w.Body.String())}}
	}
	if calls!=2 {t.Fatal(calls)}
}

func TestAdmissionBackpressureAndDatabaseErrors(t *testing.T) {
	for _,tc:=range []struct{state stateError;code int}{{"42501",403},{"23505",409},{"22023",422},{"40001",503}} {
		h:=New(inboxFunc(func(context.Context,[32]byte,storage.Submission)(storage.Receipt,error){return storage.Receipt{},tc.state}))
		w:=httptest.NewRecorder();h.ServeHTTP(w,request("{}"))
		if w.Code!=tc.code || strings.Contains(w.Body.String(),"private database detail") {t.Fatal(w.Code,w.Body.String())}
	}
	h:=New(nil)
	for i:=0;i<MaxConcurrent;i++ {h.slots<-struct{}{}}
	w:=httptest.NewRecorder();h.ServeHTTP(w,request("{}"))
	if w.Code!=503 || w.Header().Get("Retry-After")!="1" {t.Fatal(w.Code)}
	for i:=0;i<MaxConcurrent;i++ {<-h.slots}
	h.tokens=0;h.last=time.Now().Add(time.Hour)
	w=httptest.NewRecorder();h.ServeHTTP(w,request("{}"))
	if w.Code!=429 || w.Header().Get("Retry-After")!="1" {t.Fatal(w.Code)}
}
