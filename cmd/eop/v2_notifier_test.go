package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "net"
 "net/http"
 "net/url"
 "os"
 "sync"
 "testing"
 "time"

 "eop.local/s1lab/internal/storage"
 "eop.local/s1lab/internal/worker"
)

func TestPostgresV2WarningDelivery(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 notify:=open("nx_test_notifier","disposable-notifier-only")
 eval:=open("nx_test_evaluator","disposable-evaluator-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 if e=notifierDBAllowed(ctx,notify);e!=nil{t.Fatal(e)}
 if notifierDBAllowed(ctx,eval)==nil || notifierDBAllowed(ctx,owner)==nil{t.Fatal("wrong notifier role accepted")}
 if _,e=notify.ExecContext(ctx,"SELECT * FROM nexvanta.warning_delivery");e==nil{t.Fatal("direct delivery access allowed")}
 if _,e=eval.ExecContext(ctx,"SELECT * FROM nexvanta.claim_warning_delivery()");e==nil{t.Fatal("evaluator delivery access allowed")}
 exec:=func(query string,args ...any){t.Helper();if _,e:=owner.ExecContext(ctx,query,args...);e!=nil{t.Fatal(e)}}
 var tenant,id string
 if e=owner.QueryRowContext(ctx,"SELECT tenant_id::text,device_id::text FROM nexvanta.warning_incident WHERE rule='EW-CPU' AND source_class='synthetic'").Scan(&tenant,&id);e!=nil{t.Fatal(e)}
 // Reuse the preceding lifecycle fixture; no new incident is required.
 exec("UPDATE nexvanta.endpoint SET enabled=true WHERE tenant_id=$1 AND device_id=$2",tenant,id)
 n:=time.Now().UTC().Truncate(time.Microsecond)
 f:=earlyWarningFixture(n,id)
 b,e:=json.Marshal(sharedPerformance(sourceFixture,f.Performance.Snapshot.Samples));if e!=nil{t.Fatal(e)}
 in:=storage.PostgresInbox{DB:owner}
 if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"performance",CollectedAt:n,Payload:b});e!=nil{t.Fatal(e)}
 q:=worker.Queue{DB:wdb}
 if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
 exec("UPDATE nexvanta.diagnostic_work SET changed_at='2000-01-01T00:00:00Z' WHERE tenant_id=$1",tenant)
 if ok,e:=evaluateDiagnostic(ctx,eval);e!=nil || !ok{t.Fatal("evaluation failed",e)}
 // Local disposable receiver remembers stable keys for this test only.
 token:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 var mu sync.Mutex
 seen:=map[string]warningNotice{};requests:=0
 srv:=&http.Server{ReadHeaderTimeout:2*time.Second,Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="POST" || r.URL.Path!="/lab/warning-notice" || r.Header.Get("Authorization")!="Bearer "+token{w.WriteHeader(403);return}
  var v warningNotice
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,2048)).Decode(&v)!=nil || v.ID!=r.Header.Get("Idempotency-Key") || v.Tenant!=tenant || v.Device!=id{w.WriteHeader(400);return}
  mu.Lock();defer mu.Unlock()
  requests++
  if old,ok:=seen[v.ID];ok && old!=v{w.WriteHeader(409);return}
  seen[v.ID]=v
  if requests==1{w.WriteHeader(503);return} // accepted internally, acknowledgement lost
  w.Header().Set("Content-Type","application/json")
  _=json.NewEncoder(w).Encode(map[string]string{"delivery_id":v.ID,"status":"accepted"})
 })}
 ln,e:=net.Listen("tcp","127.0.0.1:8447");if e!=nil{t.Fatal("lab receiver port unavailable")}
 defer ln.Close();defer srv.Close();go srv.Serve(ln)
 c:=v2WarningNotificationClient();defer c.CloseIdleConnections()
 prioritize:=func(rule string,sequence int){
  t.Helper()
  exec("UPDATE nexvanta.warning_delivery SET available_at=clock_timestamp()+interval '1 hour' WHERE status='pending'")
  exec("UPDATE nexvanta.warning_delivery d SET available_at=clock_timestamp()-interval '1 second' FROM nexvanta.warning_outbox o WHERE d.opening_event_id=o.event_id AND o.tenant_id=$1 AND o.rule=$2 AND d.sequence=$3 AND d.status='pending'",tenant,rule,sequence)
 }
 claim:=func(rule string,sequence int)warningDelivery{t.Helper();prioritize(rule,sequence)
  j,ok,e:=claimWarningDelivery(ctx,notify);if e!=nil || !ok || j.Notice.Rule!=rule || j.Notice.Sequence!=sequence{t.Fatal("claim mismatch",e)};return j
 }
 finish:=func(j warningDelivery,accepted bool,want bool){t.Helper();if ok,e:=finishWarningDelivery(ctx,notify,j,accepted);e!=nil || ok!=want{t.Fatal("finish mismatch",e)}}
 first:=claim("EW-CPU",0)
 if sendWarningNotice(ctx,c,token,first.Notice){t.Fatal("503 accepted")}
 finish(first,false,true)
 retry:=claim("EW-CPU",0)
 if retry.Notice!=first.Notice || retry.Token==first.Token || retry.Attempt!=2{t.Fatal("stable retry identity missing")}
 finish(first,true,false)
 if !sendWarningNotice(ctx,c,token,retry.Notice){t.Fatal("receiver duplicate acknowledgement rejected")}
 finish(retry,true,true);finish(retry,true,false)
 mu.Lock();if requests!=2 || len(seen)!=1{mu.Unlock();t.Fatal("receiver dedup failed")};mu.Unlock()
 // Provisional reminder intervals measured from previous acknowledged delivery.
 reminders:=func(want int){t.Helper();var count int
  if e=notify.QueryRowContext(ctx,"SELECT nexvanta.queue_warning_reminders()").Scan(&count);e!=nil || count!=want{t.Fatal("reminder count",count,want,e)}
 }
 reminders(0)
 exec("UPDATE nexvanta.warning_delivery SET finished_at=clock_timestamp()-interval '16 minutes' WHERE delivery_id=$1",retry.Notice.ID)
 reminders(1);reminders(0)
 r1:=claim("EW-CPU",1)
 if r1.Notice.ID==retry.Notice.ID || !sendWarningNotice(ctx,c,token,r1.Notice){t.Fatal("reminder send failed")}
 finish(r1,true,true)
 exec("UPDATE nexvanta.warning_delivery SET finished_at=clock_timestamp()-interval '46 minutes' WHERE delivery_id=$1",r1.Notice.ID)
 reminders(1)
 r2:=claim("EW-CPU",2)
 if !sendWarningNotice(ctx,c,token,r2.Notice){t.Fatal("second reminder failed")}
 finish(r2,true,true);reminders(0)
 // Expired lease recovery then exhaustion; no receiver acknowledgement.
 a:=claim("EW-RAM",0)
 exec("UPDATE nexvanta.warning_delivery SET lease_until=clock_timestamp()-interval '1 second' WHERE delivery_id=$1",a.Notice.ID)
 // Reap first, then advance the retry due time explicitly.
 if _,ok,e:=claimWarningDelivery(ctx,notify);e!=nil || ok{t.Fatal("expired lease prematurely reclaimed",e)}
 bjob:=claim("EW-RAM",0)
 if bjob.Notice.ID!=a.Notice.ID || bjob.Token==a.Token || bjob.Attempt!=2{t.Fatal("expired lease identity mismatch")}
 finish(a,true,false);finish(bjob,false,true)
 last:=claim("EW-RAM",0);finish(last,false,true)
 exec("UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,id)
 if _,ok,e:=claimWarningDelivery(ctx,notify);e!=nil || ok{t.Fatal("disabled endpoint delivery",e)}
 var delivered,exhausted,suppressed int
 if e=owner.QueryRowContext(ctx,"SELECT count(*) FILTER(WHERE d.status='delivered'),count(*) FILTER(WHERE d.status='exhausted'),count(*) FILTER(WHERE d.status='suppressed') FROM nexvanta.warning_delivery d JOIN nexvanta.warning_outbox o ON o.event_id=d.opening_event_id WHERE o.tenant_id=$1",tenant).Scan(&delivered,&exhausted,&suppressed);e!=nil || delivered!=3 || exhausted!=1 || suppressed!=2{t.Fatal("delivery outcomes",delivered,exhausted,suppressed,e)}
 t.Log("V2_WARNING_DELIVERY stable_retry=true receiver_dedup=true reminders=2 delivered=3 exhausted=1 suppressed=2 expired_lease=true")
}
