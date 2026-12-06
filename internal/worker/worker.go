// Package worker processes the disposable inbox, not production diagnostics.
package worker

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"time"
	"unicode/utf8"

	"eop.local/s1lab/internal/ingestion"
)

type Job struct {
	Tenant,Receipt,Token,Stream string
	Collected time.Time
	Payload []byte
}
type Queue struct{ DB *sql.DB }

func (q Queue) Claim(ctx context.Context)(Job,bool,error) {
	var j Job
	if q.DB==nil {return j,false,errors.New("database unavailable")}
	tx,e:=q.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted})
	if e!=nil{return j,false,e}
	defer tx.Rollback()
	e=tx.QueryRowContext(ctx,"SELECT tenant_id::text,receipt_id::text,lease_token::text,stream,collected_at,payload FROM nexvanta.claim_telemetry()").Scan(&j.Tenant,&j.Receipt,&j.Token,&j.Stream,&j.Collected,&j.Payload)
	if e==sql.ErrNoRows {return Job{},false,tx.Commit()}
	if e!=nil{return Job{},false,e}
	if e=tx.Commit();e!=nil{return Job{},false,e}
	return j,true,nil
}
func (q Queue) Finish(ctx context.Context,j Job,outcome string)(bool,error) {
	if q.DB==nil{return false,errors.New("database unavailable")}
	var ok bool
	tx,e:=q.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted})
	if e!=nil{return false,e}
	defer tx.Rollback()
	e=tx.QueryRowContext(ctx,"SELECT nexvanta.finish_telemetry($1::uuid,$2::uuid,$3::uuid,$4::text)",j.Tenant,j.Receipt,j.Token,outcome).Scan(&ok)
	if e!=nil{return false,e}
	if e=tx.Commit();e!=nil{return false,e}
	return ok,nil
}
var uuidRE=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Exact fields, required non-null values, no unknown/duplicate fields.
func fields(b []byte,names ...string) (map[string]json.RawMessage,bool) {
	if !utf8.Valid(b) || !ingestion.ValidPayloadObject(b) {return nil,false}
	var m map[string]json.RawMessage
	if json.Unmarshal(b,&m)!=nil || len(m)!=len(names){return nil,false}
	for _,k:=range names {v,ok:=m[k];if !ok || bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return nil,false}}
	return m,true
}
func Outcome(j Job) string {
	if len(j.Payload)>32768 || j.Collected.IsZero(){return "invalid_payload"}
	switch j.Stream {
	case "heartbeat":
		m,ok:=fields(j.Payload,"boot_id","version","capabilities","policy_revision","spool_depth")
		if !ok{return "invalid_payload"}
		var boot,version string;var caps []string;var policy,spool int
		if json.Unmarshal(m["boot_id"],&boot)!=nil || !uuidRE.MatchString(boot) ||
			json.Unmarshal(m["version"],&version)!=nil || len(version)<1 || len(version)>80 ||
			json.Unmarshal(m["capabilities"],&caps)!=nil || caps==nil || len(caps)>100 ||
			json.Unmarshal(m["policy_revision"],&policy)!=nil || policy!=0 ||
			json.Unmarshal(m["spool_depth"],&spool)!=nil || spool!=0{return "invalid_payload"}
		for _,c:=range caps {if len(c)<1 || len(c)>100{return "invalid_payload"}}
		return "validated_heartbeat"
	case "performance":
		m,ok:=fields(j.Payload,"source","samples")
		if !ok{return "invalid_payload"}
		var source string;var samples []json.RawMessage
		if json.Unmarshal(m["source"],&source)!=nil || (source!="synthetic_fixture" && source!="windows_performance_snapshot") ||
			json.Unmarshal(m["samples"],&samples)!=nil || len(samples)<1 || len(samples)>60{return "invalid_payload"}
		var last time.Time
		for _,b:=range samples {
			v,ok:=fields(b,"at","cpu_bp","ram_bp","os_volume_used_bp")
			if !ok{return "invalid_payload"}
			var at time.Time
			if json.Unmarshal(v["at"],&at)!=nil || !at.After(last) || at.After(j.Collected) || at.Before(j.Collected.Add(-30*time.Minute)){return "invalid_payload"}
			last=at
			for _,k:=range []string{"cpu_bp","ram_bp","os_volume_used_bp"}{var x int;if json.Unmarshal(v[k],&x)!=nil || x<0 || x>10000{return "invalid_payload"}}
		}
		return "validated_performance"
	default:return "unsupported_stream"
	}
}
func (q Queue) Step(ctx context.Context)(bool,error) {
	j,ok,e:=q.Claim(ctx)
	if e!=nil || !ok{return false,e}
	ok,e=q.Finish(ctx,j,Outcome(j))
	if e!=nil{return false,e}
	if !ok{return false,errors.New("lease lost")}
	return true,nil
}
type Stats struct {Pending,Leased,Processed,Quarantined,Exhausted int64;OldestOutstandingSeconds float64}
func (q Queue) Stats(ctx context.Context)(Stats,error) {
	var s Stats
	if q.DB==nil{return s,errors.New("database unavailable")}
	e:=q.DB.QueryRowContext(ctx,`SELECT count(*) FILTER (WHERE status='pending'),count(*) FILTER (WHERE status='leased'),count(*) FILTER (WHERE status='processed'),count(*) FILTER (WHERE status='quarantined'),count(*) FILTER (WHERE status='exhausted'),COALESCE(GREATEST(0,extract(epoch FROM clock_timestamp()-min(enqueued_at) FILTER (WHERE status IN ('pending','leased')))),0)::double precision FROM nexvanta.telemetry_job`).Scan(&s.Pending,&s.Leased,&s.Processed,&s.Quarantined,&s.Exhausted,&s.OldestOutstandingSeconds)
	return s,e
}
