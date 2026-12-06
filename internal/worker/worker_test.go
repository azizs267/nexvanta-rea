package worker

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"eop.local/s1lab/internal/storage"
	_ "github.com/lib/pq"
)

func TestWorkerOutcome(t *testing.T) {
	n:=time.Now().UTC()
	perf:=fmt.Sprintf(`{"source":"synthetic_fixture","samples":[{"at":%q,"cpu_bp":9500,"ram_bp":9000,"os_volume_used_bp":8000}]}`,n.Format(time.RFC3339Nano))
	for _,v:=range []struct{stream,body,want string}{
		{"performance",perf,"validated_performance"},
		{"performance",`{"source":"synthetic_fixture","samples":[]}`,"invalid_payload"},
		{"heartbeat",`{"boot_id":"00000000-0000-0000-0000-000000000001","version":"lab","capabilities":["heartbeat"],"policy_revision":0,"spool_depth":0}`,"validated_heartbeat"},
		{"heartbeat",`{"boot_id":"x","version":"lab","capabilities":[],"policy_revision":0,"spool_depth":0}`,"invalid_payload"},
		{"heartbeat",`{"boot_id":"00000000-0000-0000-0000-000000000001","version":"lab","capabilities":[null],"policy_revision":0,"spool_depth":0}`,"invalid_payload"},
		{"system",`{}`,"unsupported_stream"},
	}{
		if got:=Outcome(Job{Stream:v.stream,Collected:n,Payload:[]byte(v.body)});got!=v.want{t.Fatal(v.stream,got,v.want)}
	}
}

func TestPostgresWorkerRecovery(t *testing.T) {
	dsn:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if dsn==""{t.Skip("disposable PostgreSQL service not configured")}
	db,e:=sql.Open("postgres",dsn);if e!=nil{t.Fatal(e)}
	defer db.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
	q:=Queue{DB:db}
	// Backfilled fixtures from previous integration checks must be drainable.
	for i:=0;i<20;i++{ok,e:=q.Step(ctx);if e!=nil{t.Fatal(e)};if !ok{break}}
	if s,e:=q.Stats(ctx);e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal(s,e)}
	const tenant="00000000-0000-0000-0000-000000000070"
	const device="00000000-0000-0000-0000-000000000071"
	if _,e=db.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant);e!=nil{t.Fatal(e)}
	if _,e=db.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,device);e!=nil{t.Fatal(e)}
	in:=storage.PostgresInbox{DB:db}
	n:=time.Now().UTC().Truncate(time.Microsecond)
	body:=[]byte(`{"boot_id":"00000000-0000-0000-0000-000000000001","version":"lab","capabilities":["heartbeat"],"policy_revision":0,"spool_depth":0}`)
	submit:=func(i int,at time.Time,stream string)(storage.Receipt,storage.Submission){
		t.Helper()
		s:=storage.Submission{Stream:stream,ID:fmt.Sprintf("00000000-0000-0000-0000-%012d",i),CollectedAt:at,Payload:body}
		r,e:=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:device},s)
		if e!=nil{t.Fatal(e)}
		return r,s
	}
	first,s:=submit(72,n,"heartbeat")
	dup,e:=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:device},s)
	if e!=nil || !dup.Duplicate || dup.ID!=first.ID{t.Fatal(dup,e)}
	newer,_:=submit(73,n.Add(time.Second),"heartbeat")
	type claim struct{j Job;ok bool;e error}
	c:=make(chan claim,2);var wg sync.WaitGroup
	for i:=0;i<2;i++{wg.Add(1);go func(){defer wg.Done();j,ok,e:=q.Claim(ctx);c<-claim{j,ok,e}}()}
	wg.Wait();close(c)
	jobs:=map[string]Job{}
	for v:=range c{if v.e!=nil || !v.ok{t.Fatal(v)};jobs[v.j.Receipt]=v.j}
	if len(jobs)!=2{t.Fatal(jobs)}
	old:=jobs[first.ID];latest:=jobs[newer.ID]
	if ok,e:=q.Finish(ctx,latest,Outcome(latest));e!=nil || !ok{t.Fatal(ok,e)}
	// Force expiry in disposable DB; no production clock modification.
	if _,e=db.ExecContext(ctx,"UPDATE nexvanta.telemetry_job SET lease_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND receipt_id=$2",tenant,old.Receipt);e!=nil{t.Fatal(e)}
	reclaimed,ok,e:=q.Claim(ctx)
	if e!=nil || !ok || reclaimed.Receipt!=old.Receipt || reclaimed.Token==old.Token{t.Fatal(reclaimed,ok,e)}
	if ok,e=q.Finish(ctx,old,"validated_heartbeat");e!=nil || ok{t.Fatal("stale lease accepted",e)}
	if ok,e=q.Finish(ctx,reclaimed,Outcome(reclaimed));e!=nil || !ok{t.Fatal(ok,e)}
	var id string
	if e=db.QueryRowContext(ctx,"SELECT receipt_id::text FROM nexvanta.telemetry_projection WHERE tenant_id=$1 AND device_id=$2 AND stream='heartbeat'",tenant,device).Scan(&id);e!=nil || id!=newer.ID{t.Fatal(id,e)}
	bad,_:=submit(74,n,"system")
	if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal(ok,e)}
	var state,outcome,kind string
	if e=db.QueryRowContext(ctx,"SELECT j.status,j.outcome,o.kind FROM nexvanta.telemetry_job j JOIN nexvanta.processing_outbox o USING(tenant_id,receipt_id) WHERE j.tenant_id=$1 AND j.receipt_id=$2",tenant,bad.ID).Scan(&state,&outcome,&kind);e!=nil || state!="quarantined" || outcome!="unsupported_stream" || kind!="telemetry_quarantined"{t.Fatal(state,outcome,kind,e)}
	exhaust,_:=submit(75,n,"heartbeat")
	for i:=0;i<3;i++{
		j,ok,e:=q.Claim(ctx);if e!=nil || !ok || j.Receipt!=exhaust.ID{t.Fatal(j,e)}
		if _,e=db.ExecContext(ctx,"UPDATE nexvanta.telemetry_job SET lease_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1 AND receipt_id=$2",tenant,j.Receipt);e!=nil{t.Fatal(e)}
	}
	if _,ok,e=q.Claim(ctx);e!=nil || ok{t.Fatal(ok,e)}
	if e=db.QueryRowContext(ctx,"SELECT j.status,j.outcome,o.kind FROM nexvanta.telemetry_job j JOIN nexvanta.processing_outbox o USING(tenant_id,receipt_id) WHERE j.tenant_id=$1 AND j.receipt_id=$2",tenant,exhaust.ID).Scan(&state,&outcome,&kind);e!=nil || state!="exhausted" || outcome!="lease_exhausted" || kind!="processing_exhausted"{t.Fatal(state,outcome,kind,e)}
	var count int
	if e=db.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_job WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=4{t.Fatal(count,e)}
}
