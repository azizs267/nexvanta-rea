// Package ingestion implements the separate lab inbox admission boundary.
// A successful receipt confirms storage only, not diagnostic evaluation.
package ingestion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"eop.local/s1lab/internal/storage"
)

const (
	MaxConcurrent = 16
	RequestsPerSecond = 100
	Burst = 100
	AdmissionTimeout = 3*time.Second
)

var uuidRE=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Handler struct {
	inbox storage.AuthenticatedInbox
	slots chan struct{}
	mu sync.Mutex
	tokens float64
	last time.Time
}

func New(inbox storage.AuthenticatedInbox) *Handler {
	return &Handler{inbox:inbox,slots:make(chan struct{},MaxConcurrent),tokens:Burst,last:time.Now()}
}

func (h *Handler) take(now time.Time) bool {
	h.mu.Lock();defer h.mu.Unlock()
	if now.After(h.last) {
		h.tokens+=now.Sub(h.last).Seconds()*RequestsPerSecond
		if h.tokens>Burst {h.tokens=Burst}
		h.last=now
	}
	if h.tokens<1 {return false}
	h.tokens--
	return true
}

func write(w http.ResponseWriter,code int,body any) {
	w.Header().Set("Content-Type","application/json")
	w.Header().Set("Cache-Control","no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func reject(w http.ResponseWriter,code int,reason string) {
	if code==429 || code==503 {w.Header().Set("Retry-After","1")}
	write(w,code,map[string]string{"error":reason})
}

func fingerprint(r *http.Request,now time.Time)([32]byte,bool) {
	var zero [32]byte
	if r.TLS==nil || len(r.TLS.VerifiedChains)==0 || len(r.TLS.PeerCertificates)==0 {return zero,false}
	leaf:=r.TLS.PeerCertificates[0]
	if leaf==nil || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) || len(leaf.Raw)==0 {return zero,false}
	for _,chain:=range r.TLS.VerifiedChains {
		if len(chain)>0 && chain[0]!=nil && bytes.Equal(chain[0].Raw,leaf.Raw) {return sha256.Sum256(leaf.Raw),true}
	}
	return zero,false
}

func oneHeader(r *http.Request,name string) string {
	v:=r.Header.Values(name)
	if len(v)!=1 {return ""}
	return v[0]
}

// Reject duplicate object keys, including nested keys, and bounded depth.
// No identity fields at the root: identity belongs to verified TLS only.
// This validates structure, not stream-specific telemetry semantics.
func ValidPayloadObject(b []byte) bool {
	d:=json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var value func(int,bool)bool
	value=func(depth int,root bool)bool {
		if depth>32 {return false}
		t,e:=d.Token()
		if e!=nil {return false}
		switch t {
		case json.Delim('{'):
			seen:=map[string]bool{}
			for d.More() {
				k,e:=d.Token();key,ok:=k.(string)
				if e!=nil || !ok || seen[key] || (root && (strings.EqualFold(key,"tenant_id") || strings.EqualFold(key,"device_id"))) {return false}
				seen[key]=true
				if !value(depth+1,false) {return false}
			}
			end,e:=d.Token();return e==nil && end==json.Delim('}')
		case json.Delim('['):
			if root {return false}
			for d.More() {if !value(depth+1,false) {return false}}
			end,e:=d.Token();return e==nil && end==json.Delim(']')
		default:return !root && t!=json.Delim('}') && t!=json.Delim(']')
		}
	}
	return value(0,true) && d.Decode(new(any))==io.EOF
}

func (h *Handler) ServeHTTP(w http.ResponseWriter,r *http.Request) {
	w.Header().Set("Cache-Control","no-store")
	if r.URL.Path!="/lab/v2/telemetry" || r.URL.RawQuery!="" {reject(w,404,"not_found");return}
	if r.Method!=http.MethodPost {w.Header().Set("Allow","POST");reject(w,405,"method_not_allowed");return}
	now:=time.Now()
	fp,ok:=fingerprint(r,now)
	if !ok {reject(w,401,"verified_device_certificate_required");return}
	media,_,e:=mime.ParseMediaType(oneHeader(r,"Content-Type"))
	if e!=nil || media!="application/json" || r.Header.Get("Content-Encoding")!="" {reject(w,415,"json_required");return}
	id,stream:=oneHeader(r,"X-Submission-ID"),oneHeader(r,"X-Telemetry-Stream")
	collected,e:=time.Parse(time.RFC3339Nano,oneHeader(r,"X-Collected-At"))
	if !uuidRE.MatchString(id) || e!=nil || collected.IsZero() || collected.Year()<1 || collected.Year()>9999 || collected.Nanosecond()%1000!=0 || collected.After(now.Add(2*time.Minute)) {reject(w,422,"invalid_submission_metadata");return}
	switch stream {case "heartbeat","performance","system","application","inventory","drivers","software":default:reject(w,422,"invalid_stream");return}
	if r.ContentLength>storage.MaxPayload {reject(w,413,"payload_too_large");return}
	select {case h.slots<-struct{}{}:defer func(){<-h.slots}();default:reject(w,503,"admission_busy");return}
	if !h.take(now) {reject(w,429,"rate_limit");return}
	r.Body=http.MaxBytesReader(w,r.Body,storage.MaxPayload)
	b,e:=io.ReadAll(r.Body)
	if e!=nil {
		var limit *http.MaxBytesError
		if errors.As(e,&limit) {reject(w,413,"payload_too_large")} else {reject(w,400,"invalid_body")}
		return
	}
	if !utf8.Valid(b) || !json.Valid(b) || !ValidPayloadObject(b) {reject(w,422,"invalid_payload_object");return}
	if h.inbox==nil {reject(w,503,"storage_unavailable");return}
	ctx,cancel:=context.WithTimeout(r.Context(),AdmissionTimeout);defer cancel()
	out,e:=h.inbox.AcceptCertificate(ctx,fp,storage.Submission{Stream:stream,ID:id,CollectedAt:collected.UTC(),Payload:b})
	if e!=nil {
		var state interface{SQLState()string}
		if errors.As(e,&state) {
			switch state.SQLState() {
			case "42501":reject(w,403,"endpoint_not_authorized");return
			case "23505":reject(w,409,"submission_conflict");return
			case "22023":reject(w,422,"invalid_submission");return
			}
		}
		reject(w,503,"storage_unavailable_retry_same_submission");return
	}
	if !uuidRE.MatchString(out.ID) || out.AcceptedAt.IsZero() {reject(w,503,"invalid_receipt_retry_same_submission");return}
	code:=201;if out.Duplicate {code=200}
	write(w,code,struct {
		ReceiptID string `json:"receipt_id"`
		AcceptedAt time.Time `json:"accepted_at"`
		Duplicate bool `json:"duplicate"`
		Status string `json:"status"`
	}{out.ID,out.AcceptedAt.UTC(),out.Duplicate,"accepted_not_processed"})
}
