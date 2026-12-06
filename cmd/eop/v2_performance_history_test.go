package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "net/url"
 "os"
 "testing"
 "time"

 "eop.local/s1lab/internal/storage"
 "eop.local/s1lab/internal/worker"
)

func TestV2HistoryQuality(t *testing.T){
 n:=time.Now().UTC().Truncate(time.Microsecond)
 f:=earlyWarningFixture(n,uuid())
 p:=f.Performance.Snapshot.Samples
 f.Performance.Snapshot.Samples=[]PerformanceSample{p[len(p)-1]}
 rows:=[]historySample{}
 for _,s:=range p{rows=append(rows,historySample{"recent",s,uuid()})}
 rows=append(rows,historySample{"hourly",p[len(p)-1],uuid()})
 good:=f
 r:=mergeV2History(&good,n,rows,false)
 if r.Status!="bounded_history_available" || len(r.Recent)!=7{t.Fatal(r.Status)}
 if _,ok:=earlyWarningByRule(makeEarlyWarningReport(good,n),"EW-CPU");!ok{t.Fatal("sustained pressure not detected")}
 bad:=f
 if r=mergeV2History(&bad,n,rows,true);r.Status!="conflicting_or_uncertain_history" || bad.Performance!=nil{t.Fatal("conflict not suppressed")}
 bad=f
 if r=mergeV2History(&bad,n,rows[:len(rows)-1],false);r.Status!="history_missing_or_over_limit" || bad.Performance!=nil{t.Fatal("missing history not suppressed")}
 bad=f
 if r=mergeV2History(&bad,n.Add(time.Hour),rows,false);r.Status!="latest_not_eligible"{t.Fatal("stale history eligible")}
}

func TestPostgresV2PerformanceHistory(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 diag:=open("nx_test_diagnostics","disposable-diagnostics-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 if e=diagnosticDBAllowed(ctx,diag);e!=nil{t.Fatal(e)}
 if _,e=diag.ExecContext(ctx,"SELECT cpu FROM nexvanta.performance_sample LIMIT 1");e==nil{t.Fatal("direct history read allowed")}
 q:=worker.Queue{DB:wdb}
 s,e:=q.Stats(ctx);if e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal("prior queue not drained")}
 tenant,id:=uuid(),uuid()
 if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant);e!=nil{t.Fatal(e)}
 if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,id);e!=nil{t.Fatal(e)}
 n:=time.Now().UTC().Truncate(time.Microsecond)
 in:=storage.PostgresInbox{DB:owner}
 submit:=func(src string,p PerformanceSample){
  t.Helper();b,e:=json.Marshal(sharedPerformance(src,[]PerformanceSample{p}));if e!=nil{t.Fatal(e)}
  if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"performance",CollectedAt:p.At,Payload:b});e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
 }
 // 49 observations spanning 96h, then six additional one-minute readings.
 // All are explicitly synthetic and generated independently, not actual disk trends.
 var old PerformanceSample
 for i:=0;i<48;i++{
  p:=PerformanceSample{n.Add(time.Duration(i-48)*2*time.Hour),5000,5000,8040+i*20}
  if i==0{old=p}
  submit(sourceFixture,p)
 }
 for i:=6;i>=0;i--{submit(sourceFixture,PerformanceSample{n.Add(-time.Duration(i)*time.Minute),9500,9200,9000})}
 submit(sourceFixture,old) // overlapping identical observation, new receipt
 submit(performanceWindows,PerformanceSample{n,1000,1000,2000}) // simulated native label
 r,e:=readV2Diagnostics(ctx,diag,tenant,id,"synthetic")
 if e!=nil || r.PerformanceHistory.Status!="bounded_history_available" || len(r.PerformanceHistory.Recent)!=7{t.Fatal("history missing",e,r.PerformanceHistory.Status)}
 for _,rule:=range []string{"EW-CPU","EW-RAM"}{if _,ok:=earlyWarningByRule(r.EarlyWarnings,rule);!ok{t.Fatal(rule)}}
 cap:=r.EarlyWarnings.Capacity
 if cap==nil || !cap.Warning || cap.Status!="projected_threshold" || cap.DaysToThreshold==nil || *cap.DaysToThreshold<1 || *cap.DaysToThreshold>4{t.Fatal("expected conditional threshold estimate",cap)}
 var count int
 if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.performance_sample WHERE tenant_id=$1 AND device_id=$2 AND source='synthetic_fixture'",tenant,id).Scan(&count);e!=nil || count!=55{t.Fatal("duplicate sample inserted",count,e)}
 old.CPU++
 submit(sourceFixture,old)
 r,e=readV2Diagnostics(ctx,diag,tenant,id,"synthetic")
 if e!=nil || r.PerformanceHistory.Status!="conflicting_or_uncertain_history" || r.EarlyWarnings.Capacity!=nil || len(r.EarlyWarnings.Signals)!=0{t.Fatal("conflict failed closed",e)}
 r,e=readV2Diagnostics(ctx,diag,tenant,id,"native")
 if e!=nil || r.PerformanceHistory.Status!="bounded_history_available" || len(r.PerformanceHistory.Recent)!=1 || len(r.EarlyWarnings.Signals)!=0{t.Fatal("source conflict leaked",e)}
 t.Log("V2_PERFORMANCE_HISTORY unique_synthetic_samples=55 sustained_cpu=true sustained_ram=true conditional_capacity=true duplicate_sample=true conflict_suppressed=true source_isolation=true")
}
