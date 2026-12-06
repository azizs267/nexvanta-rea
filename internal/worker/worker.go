// Package worker processes the disposable inbox, not production diagnostics.
package worker

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"eop.local/s1lab/internal/telemetry"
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
func Outcome(j Job) string {
	if len(j.Payload)>telemetry.MaxPayload || j.Collected.IsZero(){return "invalid_payload"}
	switch j.Stream{
	case "heartbeat":
		if _,e:=telemetry.DecodeHeartbeat(j.Payload);e!=nil{return "invalid_payload"}
		return "validated_heartbeat"
	case "performance":
		if _,e:=telemetry.DecodePerformance(j.Payload,j.Collected);e!=nil{return "invalid_payload"}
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
	e:=q.DB.QueryRowContext(ctx,`SELECT pending,leased,processed,quarantined,exhausted,oldest_seconds FROM nexvanta.worker_stats()`).Scan(&s.Pending,&s.Leased,&s.Processed,&s.Quarantined,&s.Exhausted,&s.OldestOutstandingSeconds)
	return s,e
}
