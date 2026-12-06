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

func TestV2DiagnosticEvidenceParity(t *testing.T){
 n:=time.Now().UTC()
 fixture:=earlyWarningFixture(n,uuid())
 d:=Device{ID:fixture.ID}
 for _,v:=range []struct{stream string;body any}{
  {"performance",sharedPerformance(fixture.Performance.Snapshot.Source,fixture.Performance.Snapshot.Samples)},
  {"system",sharedEvents(fixture.Reliability.Snapshot.Source,fixture.Reliability.Snapshot.Events,false)},
  {"application",sharedEvents(fixture.Application.Snapshot.Source,fixture.Application.Snapshot.Events,false)},
 }{
  b,e:=json.Marshal(v.body);if e!=nil{t.Fatal(e)}
  cov:="bounded";if v.stream=="performance"{cov="observed"}
  ref:=V2EvidenceReference{Stream:v.stream,Source:sourceFixture,Coverage:cov,ReceiptID:uuid(),CollectedAt:n,AcceptedAt:n}
  if e=applyV2Evidence(&d,"synthetic",ref,b);e!=nil{t.Fatal(e)}
  if e=applyV2Evidence(&Device{ID:d.ID},"native",ref,b);e==nil{t.Fatal("mixed source")}
 }
 r:=makeUnifiedDiagnostics(d,n)
 want:=makeUnifiedDiagnostics(fixture,n)
 a,_:=json.Marshal(r);b,_:=json.Marshal(want)
 if string(a)!=string(b) || r.RootCause!="unknown"{t.Fatal("diagnostic parity failed")}
 w:=makeEarlyWarningReport(d,n)
 if len(w.Signals)!=4 || len(w.History)!=0{t.Fatal("warning parity failed")}
 if len(makeEarlyWarningReport(d,n.Add(time.Hour)).Signals)!=0{t.Fatal("stale signal")}
}

func TestPostgresV2Diagnostics(t *testing.T){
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
 if diagnosticDBAllowed(ctx,owner)==nil || diagnosticDBAllowed(ctx,wdb)==nil{t.Fatal("privileged or wrong role accepted")}
 if _,e=diag.ExecContext(ctx,"SELECT payload FROM nexvanta.telemetry_inbox LIMIT 1");e==nil{t.Fatal("arbitrary inbox read allowed")}
 if _,e=wdb.ExecContext(ctx,"SELECT * FROM nexvanta.diagnostic_evidence(NULL,NULL,'native')");e==nil{t.Fatal("worker diagnostic access allowed")}
 q:=worker.Queue{DB:wdb}
 s,e:=q.Stats(ctx);if e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal("prior queue not drained")}
 tenant,other,id:=uuid(),uuid(),uuid()
 for _,v:=range []string{tenant,other}{
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",v);e!=nil{t.Fatal(e)}
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",v,id);e!=nil{t.Fatal(e)}
 }
 n:=time.Now().UTC().Truncate(time.Microsecond)
 f:=earlyWarningFixture(n,id)
 in:=storage.PostgresInbox{DB:owner}
 submit:=func(tenant,stream string,at time.Time,body any){
  t.Helper();b,e:=json.Marshal(body);if e!=nil{t.Fatal(e)}
  if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:stream,CollectedAt:at,Payload:b});e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
 }
 submit(tenant,"system",n,sharedEvents(sourceFixture,f.Reliability.Snapshot.Events,false))
 submit(tenant,"application",n,sharedEvents(sourceFixture,f.Application.Snapshot.Events,false))
 submit(tenant,"performance",n,sharedPerformance(sourceFixture,f.Performance.Snapshot.Samples))
 // Native-labeled synthetic fixture only: incomplete, no cross-source evidence.
 submit(tenant,"system",n,sharedEvents(sourceWindows,f.Reliability.Snapshot.Events,true))
 r,e:=readV2Diagnostics(ctx,diag,tenant,id,"synthetic")
 if e!=nil || len(r.Evidence)!=3 || r.Diagnostics.RootCause!="unknown" || len(r.EarlyWarnings.Signals)!=4{t.Fatal("diagnostic parity failed",e)}
 for _,rule:=range []string{"EW-RESTART","EW-APP","EW-CPU","EW-RAM"}{if _,ok:=earlyWarningByRule(r.EarlyWarnings,rule);!ok{t.Fatal(rule)}}
 r,e=readV2Diagnostics(ctx,diag,tenant,id,"native")
 if e!=nil || len(r.Evidence)!=1 || len(r.EarlyWarnings.Signals)!=0 || r.Diagnostics.Status!="evidence_unavailable"{t.Fatal("source isolation failed",e)}
 r,e=readV2Diagnostics(ctx,diag,other,id,"synthetic")
 if e!=nil || len(r.Evidence)!=0 || r.Diagnostics.Status!="evidence_unavailable"{t.Fatal("tenant scope failed",e)}
 if _,e=readV2Diagnostics(ctx,diag,tenant,uuid(),"synthetic");e==nil{t.Fatal("unknown endpoint accepted")}
 if _,e=owner.ExecContext(ctx,"UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,id);e!=nil{t.Fatal(e)}
 r,e=readV2Diagnostics(ctx,diag,tenant,id,"synthetic")
 if e!=nil || len(r.Evidence)!=0 || r.Diagnostics.Status!="device_disabled"{t.Fatal("disabled evidence exposed",e)}
 t.Log("V2_DIAGNOSTICS parity=true restart=true application=true cpu=true ram=true source_isolation=true tenant_scope=true disabled=true")
}
