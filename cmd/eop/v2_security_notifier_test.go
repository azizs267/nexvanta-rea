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

func TestPostgresV2SecurityNotification(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 pub:=open("nx_test_advisory_publisher","disposable-advisory-only")
 eval:=open("nx_test_evaluator","disposable-evaluator-only")
 notify:=open("nx_test_notifier","disposable-notifier-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 if e=notifierDBAllowed(ctx,notify);e!=nil{t.Fatal(e)}
 if _,e=eval.ExecContext(ctx,"SELECT * FROM nexvanta.claim_security_delivery()");e==nil{t.Fatal("evaluator can claim delivery")}
 if _,e=notify.ExecContext(ctx,"SELECT * FROM nexvanta.security_outbox");e==nil{t.Fatal("notifier raw access")}
 exec:=func(query string,args ...any){t.Helper();if _,e:=owner.ExecContext(ctx,query,args...);e!=nil{t.Fatal(e)}}
 tenant,id:=uuid(),uuid()
 exec("INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant)
 exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,id)
 n:=time.Now().UTC().Truncate(time.Microsecond)
 bundle:=v2ReviewedBundle(t,n,sourceFixture)
 body,e:=json.Marshal(bundle);if e!=nil{t.Fatal(e)}
 if ok,e:=publishV2Bundle(ctx,pub,tenant,0,body);e!=nil || !ok{t.Fatal("publication",e)}
 q:=worker.Queue{DB:wdb};in:=storage.PostgresInbox{DB:owner}
 submit:=func(){t.Helper()
  at:=time.Now().UTC().Truncate(time.Microsecond)
  p:=SoftwareSnapshot{Source:sourceFixture,Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","1.2.3"}}}
  b,e:=json.Marshal(sharedSoftware(p));if e!=nil{t.Fatal(e)}
  if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"software",CollectedAt:at,Payload:b});e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker",e)}
 }
 evaluate:=func(){t.Helper();exec("UPDATE nexvanta.security_work SET changed_at='2000-01-01T00:00:00Z' WHERE tenant_id=$1",tenant)
  if ok,e:=evaluateSecurityReview(ctx,eval);e!=nil || !ok{t.Fatal("evaluation",e)}
 }
 submit();evaluate();submit()
 // Opening notice is blocked while inventory generation is dirty. Prior
 // disabled fixture is suppressed by the claim function, not delivered.
 if _,ok,e:=claimSecurityDelivery(ctx,notify);e!=nil || ok{t.Fatal("stale opening claimed",e)}
 evaluate()
 var count int
 if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.security_outbox WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=1{t.Fatal("duplicate opening",e)}
 token:="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
 var mu sync.Mutex
 seen:=map[string]securityNotice{};requests:=0
 srv:=&http.Server{ReadHeaderTimeout:2*time.Second,Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method!="POST" || r.URL.Path!="/lab/security-notice" || r.Header.Get("Authorization")!="Bearer "+token{w.WriteHeader(403);return}
  var v securityNotice
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,2048)).Decode(&v)!=nil || v.ID!=r.Header.Get("Idempotency-Key") || v.Tenant!=tenant || v.Device!=id || !v2NoticeCVERE.MatchString(v.CVE){w.WriteHeader(400);return}
  mu.Lock();defer mu.Unlock()
  requests++
  if old,ok:=seen[v.ID];ok && old!=v{w.WriteHeader(409);return}
  seen[v.ID]=v
  if requests==1{w.WriteHeader(503);return}
  _=json.NewEncoder(w).Encode(map[string]string{"delivery_id":v.ID,"status":"accepted"})
 })}
 ln,e:=net.Listen("tcp","127.0.0.1:8447");if e!=nil{t.Fatal("lab receiver port unavailable")}
 defer ln.Close();defer srv.Close();go srv.Serve(ln)
 c:=v2WarningNotificationClient();defer c.CloseIdleConnections()
 claim:=func(sequence int)securityDelivery{t.Helper()
  j,ok,e:=claimSecurityDelivery(ctx,notify);if e!=nil || !ok || j.Notice.Tenant!=tenant || j.Notice.Device!=id || j.Notice.Sequence!=sequence{t.Fatal("claim",e)};return j
 }
 finish:=func(j securityDelivery,accepted,want bool){t.Helper();if ok,e:=finishSecurityDelivery(ctx,notify,j,accepted);e!=nil || ok!=want{t.Fatal("finish",ok,e)}}
 first:=claim(0)
 if sendSecurityNotice(ctx,c,token,first.Notice){t.Fatal("503 accepted")}
 finish(first,false,true)
 exec("UPDATE nexvanta.security_delivery SET available_at=clock_timestamp()-interval '1 second' WHERE delivery_id=$1",first.Notice.ID)
 retry:=claim(0)
 if retry.Notice!=first.Notice || retry.Token==first.Token || retry.Attempt!=2{t.Fatal("retry identity")}
 finish(first,true,false)
 if !sendSecurityNotice(ctx,c,token,retry.Notice){t.Fatal("retry not accepted")}
 finish(retry,true,true);finish(retry,true,false)
 mu.Lock();if requests!=2 || len(seen)!=1{mu.Unlock();t.Fatal("receiver dedup")};mu.Unlock()
 reminders:=func(want int){t.Helper();var n int
  if e=notify.QueryRowContext(ctx,"SELECT nexvanta.queue_security_reminders()").Scan(&n);e!=nil || n!=want{t.Fatal("reminder count",n,want,e)}
 }
 reminders(0)
 exec("UPDATE nexvanta.security_delivery SET finished_at=clock_timestamp()-interval '16 minutes' WHERE delivery_id=$1",retry.Notice.ID)
 reminders(1);reminders(0)
 // Recheck current evidence at claim, not merely enqueue.
 submit()
 if _,ok,e:=claimSecurityDelivery(ctx,notify);e!=nil || ok{t.Fatal("dirty reminder claimed",e)}
 evaluate()
 r1:=claim(1)
 if !sendSecurityNotice(ctx,c,token,r1.Notice){t.Fatal("reminder rejected")}
 finish(r1,true,true)
 exec("UPDATE nexvanta.security_delivery SET finished_at=clock_timestamp()-interval '46 minutes' WHERE delivery_id=$1",r1.Notice.ID)
 reminders(1)
 // Real manager acknowledgement suppresses pending reminder.
 exec("UPDATE nexvanta.tenant_principal SET tenant_id=$1,enabled=true WHERE role_name='nx_test_manager'",tenant)
 tx,e:=owner.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)};defer tx.Rollback()
 if _,e=tx.ExecContext(ctx,"SET LOCAL SESSION AUTHORIZATION nx_test_manager");e!=nil{t.Fatal(e)}
 var ok bool
 if e=tx.QueryRowContext(ctx,"SELECT nexvanta.transition_security_incident($1,'synthetic',$2,0,'acknowledge',NULL)",id,first.Notice.CVE).Scan(&ok);e!=nil || !ok{t.Fatal("acknowledge",e)}
 if e=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_security_deliveries($1,NULL,NULL,NULL)",id).Scan(&count);e!=nil || count!=3{t.Fatal("manager delivery review",count,e)}
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 if _,ok,e=claimSecurityDelivery(ctx,notify);e!=nil || ok{t.Fatal("acknowledged reminder claimed",e)}
 reminders(0)
 exec("UPDATE nexvanta.tenant_principal SET tenant_id='00000000-0000-0000-0000-000000000081',enabled=false WHERE role_name='nx_test_manager'")
 var delivered,suppressed int
 if e=owner.QueryRowContext(ctx,"SELECT count(*) FILTER(WHERE d.status='delivered'),count(*) FILTER(WHERE d.status='suppressed') FROM nexvanta.security_delivery d JOIN nexvanta.security_outbox o ON o.event_id=d.opening_event_id WHERE o.tenant_id=$1",tenant).Scan(&delivered,&suppressed);e!=nil || delivered!=2 || suppressed!=1{t.Fatal("delivery ledger",delivered,suppressed,e)}
 t.Log("V2_SECURITY_NOTIFICATION stale_opening_blocked=true stale_reminder_blocked=true stable_retry=true receiver_dedup=true delivered=2 acknowledged_suppressed=true")
}
