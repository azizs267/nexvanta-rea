// Package telemetry is the shared lab payload contract for v1 and v2.
// Transport identity, freshness at admission, and receipt state are separate.
package telemetry

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)
const PerformanceWindows="windows_performance_snapshot"
const SourceFixture="synthetic_fixture"
const PerformanceLimit=60
const PerformanceWindow=30*time.Minute
const MaxPayload=32768
var uuidRE=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type PerformanceSample struct {
	At   time.Time `json:"at"`
	CPU  int       `json:"cpu_bp"`
	RAM  int       `json:"ram_bp"`
	Disk int       `json:"os_volume_used_bp"`
}

func (s *PerformanceSample) UnmarshalJSON(b []byte) error {
	d := json.NewDecoder(bytes.NewReader(b))
	start, e := d.Token()
	if e != nil || start != json.Delim('{') {
		return errors.New("sample object required")
	}
	seen := map[string]bool{}
	for d.More() {
		k, e := d.Token()
		key, ok := k.(string)
		if e != nil || !ok || seen[key] {
			return errors.New("invalid sample field")
		}
		seen[key] = true
		var raw json.RawMessage
		if d.Decode(&raw) != nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return errors.New("invalid sample value")
		}
		var dst any
		switch key {
		case "at":
			dst = &s.At
		case "cpu_bp":
			dst = &s.CPU
		case "ram_bp":
			dst = &s.RAM
		case "os_volume_used_bp":
			dst = &s.Disk
		default:
			return errors.New("unknown sample field")
		}
		if json.Unmarshal(raw, dst) != nil {
			return errors.New("invalid sample value")
		}
	}
	if _, e = d.Token(); e != nil || len(seen) != 4 || d.Decode(new(any)) != io.EOF {
		return errors.New("incomplete sample")
	}
	return nil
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


type Heartbeat struct {
	BootID string `json:"boot_id"`
	Version string `json:"version"`
	Capabilities []string `json:"capabilities"`
	PolicyRevision int `json:"policy_revision"`
	SpoolDepth int `json:"spool_depth"`
}
type Performance struct{
	Source string `json:"source"`
	Samples []PerformanceSample `json:"samples"`
}

func ValidateHeartbeat(h Heartbeat)error{
	if !uuidRE.MatchString(h.BootID) || h.Version=="" || len(h.Version)>80 || h.Capabilities==nil || len(h.Capabilities)>100 || h.PolicyRevision!=0 || h.SpoolDepth!=0{return errors.New("invalid heartbeat")}
	for _,v:=range h.Capabilities{if len(v)==0 || len(v)>100{return errors.New("invalid capability")}}
	return nil
}

// Validates evidence relative to collection time, not current server time.
// V1 enforces freshness independently; delayed V2 replay is not fresh evidence.
func ValidatePerformance(p Performance, collected time.Time)error{
	if (p.Source!=SourceFixture && p.Source!=PerformanceWindows) || collected.IsZero() || len(p.Samples)==0 || len(p.Samples)>PerformanceLimit{return errors.New("invalid performance envelope")}
	var last time.Time
	for _,s:=range p.Samples{
		if s.At.IsZero() || s.At.After(collected) || s.At.Before(collected.Add(-PerformanceWindow)) || !s.At.After(last) || s.CPU<0 || s.CPU>10000 || s.RAM<0 || s.RAM>10000 || s.Disk<0 || s.Disk>10000{return errors.New("invalid sample")}
		last=s.At
	}
	return nil
}

func exact(b []byte, names ...string)bool{
	if len(b)>MaxPayload || !utf8.Valid(b) || !ValidPayloadObject(b){return false}
	var m map[string]json.RawMessage
	if json.Unmarshal(b,&m)!=nil || len(m)!=len(names){return false}
	for _,k:=range names{v,ok:=m[k];if !ok || bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return false}}
	return true
}
func DecodeHeartbeat(b []byte)(Heartbeat,error){
	var h Heartbeat
	if !exact(b,"boot_id","version","capabilities","policy_revision","spool_depth") || json.Unmarshal(b,&h)!=nil{return h,errors.New("invalid heartbeat payload")}
	return h,ValidateHeartbeat(h)
}
func DecodePerformance(b []byte,collected time.Time)(Performance,error){
	var p Performance
	if !exact(b,"source","samples") || json.Unmarshal(b,&p)!=nil{return p,errors.New("invalid performance payload")}
	return p,ValidatePerformance(p,collected)
}
