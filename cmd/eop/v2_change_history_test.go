package main

import (
 "context"
 "database/sql"
 "net/url"
 "os"
 "testing"
 "time"

 "eop.local/s1lab/internal/storage"
 "eop.local/s1lab/internal/worker"
)

func TestPostgresV2ChangeHistory(t *testing.T){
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
 if _,e=wdb.ExecContext(ctx,"SELECT * FROM nexvanta.diagnostic_change_history(NULL,NULL,'drivers','synthetic_fixture',NULL)");e==nil{t.Fatal("worker change history access allowed")}
 q:=worker.Queue{DB:wdb}
 s,e:=q.Stats(ctx);if e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal("prior queue not drained")}
 tenant,id:=uuid(),uuid()
 if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant);e!=nil{t.Fatal(e)}
 if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,id);e!=nil{t.Fatal(e)}
 n:=time.Now().UTC().Truncate(time.Microsecond)
 old:=n.Add(-5*time.Minute)
 in:=storage.PostgresInbox{DB:owner}
 submit:=func(stream string,at time.Time,body string)storage.Receipt{
  t.Helper()
  r,e:=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:stream,CollectedAt:at,Payload:[]byte(body)})
  if e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
  return r
 }
 driverOld:=`{"source":"synthetic_fixture","complete":true,"drivers":[{"inf":"oem1.inf","version":"1.0"}]}`
 driverNew:=`{"source":"synthetic_fixture","complete":true,"drivers":[{"inf":"oem1.inf","version":"2.0"}]}`
 prev:=submit("drivers",old,driverOld)
 latest:=submit("drivers",n,driverNew)
 submit("software",old,`{"source":"synthetic_fixture","complete":true,"software":[{"name":"Lab App","publisher":"Lab Vendor","version":"1.0"}]}`)
 submit("software",n,`{"source":"synthetic_fixture","complete":true,"software":[{"name":"Lab App","publisher":"Lab Vendor","version":"2.0"}]}`)
 submit("inventory",old,`{"source":"synthetic_fixture","process_visible_logical_cpus":4,"os_visible_ram_bytes":1000,"os_volume_caller_total_bytes":10000}`)
 submit("inventory",n,`{"source":"synthetic_fixture","process_visible_logical_cpus":8,"os_visible_ram_bytes":2000,"os_volume_caller_total_bytes":10000}`)
 submit("drivers",n,`{"source":"windows_pnp_driver_snapshot","complete":true,"drivers":[{"inf":"oem1.inf","version":"9.0"}]}`)
 lookup:=func(class string)map[string]V2ChangeReview{
  t.Helper();r,e:=readV2Diagnostics(ctx,diag,tenant,id,class);if e!=nil{t.Fatal(e)}
  if r.Diagnostics.RootCause!="unknown"{t.Fatal("causal claim")}
  out:=map[string]V2ChangeReview{};for _,v:=range r.Changes{out[v.Stream]=v};return out
 }
 r:=lookup("synthetic")
 d:=r["drivers"]
 if d.Status!="tuple_difference_observed" || d.Added!=1 || d.Removed!=1 || d.Latest==nil || d.Previous==nil || d.Latest.ReceiptID!=latest.ID || d.Previous.ReceiptID!=prev.ID{t.Fatal("driver history mismatch",d)}
 if r["software"].Status!="tuple_difference_observed" || r["inventory"].Status!="counter_difference_observed" || len(r["inventory"].ChangedCounters)!=2{t.Fatal("change mismatch",r)}
 if lookup("native")["drivers"].Status!="previous_snapshot_missing"{t.Fatal("source mixing")}
 submit("drivers",n,driverNew)
 if lookup("synthetic")["drivers"].Status!="tuple_difference_observed"{t.Fatal("identical repeat suppressed")}
 submit("drivers",n,driverOld)
 if lookup("synthetic")["drivers"].Status!="conflicting_snapshot"{t.Fatal("conflicting receipt not suppressed")}
 submit("software",n.Add(-time.Minute),`{"source":"synthetic_fixture","complete":false,"software":[]}`)
 // Delayed arrival of the earlier observation must not be treated as
 // an ordered change history. Capture another current observation after it
 // to isolate the incomplete-baseline gate.
 if lookup("synthetic")["software"].Status!="stale_or_unordered_snapshot"{t.Fatal("out-of-order receipt not suppressed")}
 submit("software",time.Now().UTC().Truncate(time.Microsecond),`{"source":"synthetic_fixture","complete":true,"software":[{"name":"Lab App","publisher":"Lab Vendor","version":"2.0"}]}`)
 // The immediately preceding distinct snapshot is the complete n snapshot.
 // Use a new incomplete observation followed by a newer complete snapshot.
 incompleteAt:=time.Now().UTC().Truncate(time.Microsecond)
 submit("software",incompleteAt,`{"source":"synthetic_fixture","complete":false,"software":[]}`)
 submit("software",time.Now().UTC().Truncate(time.Microsecond),`{"source":"synthetic_fixture","complete":true,"software":[{"name":"Lab App","publisher":"Lab Vendor","version":"3.0"}]}`)
 if lookup("synthetic")["software"].Status!="not_comparable"{t.Fatal("incomplete adjacent snapshot skipped")}
 t.Log("V2_CHANGE_HISTORY driver=true software=true hardware=true identical_repeat=true conflict_suppressed=true incomplete_suppressed=true source_isolation=true")
}

func TestV2ChangeHistoryDelayedBaseline(t *testing.T){
 n:=time.Now().UTC().Truncate(time.Microsecond)
 old:=n.Add(-time.Hour)
 id:=uuid()
 latest:=V2EvidenceReference{Stream:"drivers",Source:sourceFixture,Coverage:"complete",ReceiptID:uuid(),CollectedAt:n,AcceptedAt:n}
 previous:=V2EvidenceReference{Stream:"drivers",Source:sourceFixture,Coverage:"complete",ReceiptID:uuid(),CollectedAt:old,AcceptedAt:n.Add(-time.Second)}
 a:=[]byte(`{"source":"synthetic_fixture","complete":true,"drivers":[{"inf":"oem1.inf","version":"2.0"}]}`)
 b:=[]byte(`{"source":"synthetic_fixture","complete":true,"drivers":[{"inf":"oem1.inf","version":"1.0"}]}`)
 d:=Device{ID:id}
 if e:=applyV2Evidence(&d,"synthetic",latest,a);e!=nil{t.Fatal(e)}
 r,e:=compareV2Change(&d,"synthetic",n,latest,[]changeSnapshot{{latest,a},{previous,b}},false)
 if e!=nil || r.Status!="not_comparable" || d.PreviousDrivers!=nil{t.Fatal("delayed baseline became eligible",r.Status,e)}
}
