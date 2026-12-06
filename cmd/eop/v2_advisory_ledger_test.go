package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "net/url"
 "os"
 "sync"
 "testing"
 "time"

 "eop.local/s1lab/internal/storage"
 "eop.local/s1lab/internal/worker"
)

func TestPostgresV2AdvisoryLedger(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 pub:=open("nx_test_advisory_publisher","disposable-advisory-only")
 diag:=open("nx_test_diagnostics","disposable-diagnostics-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 if e=advisoryPublisherAllowed(ctx,pub);e!=nil{t.Fatal(e)}
 if advisoryPublisherAllowed(ctx,diag)==nil || advisoryPublisherAllowed(ctx,owner)==nil || diagnosticDBAllowed(ctx,pub)==nil{t.Fatal("role separation failed")}
 if _,e=pub.ExecContext(ctx,"SELECT bundle FROM nexvanta.advisory_bundle_revision");e==nil{t.Fatal("direct bundle access allowed")}
 if _,e=pub.ExecContext(ctx,"SELECT * FROM nexvanta.diagnostic_evidence(NULL,NULL,'synthetic')");e==nil{t.Fatal("publisher raw evidence access allowed")}
 tenant,other,id:=uuid(),uuid(),uuid()
 for _,v:=range []string{tenant,other}{
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",v);e!=nil{t.Fatal(e)}
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",v,id);e!=nil{t.Fatal(e)}
 }
 now:=time.Now().UTC().Truncate(time.Microsecond)
 first:=v2ReviewedBundle(t,now.Add(-time.Minute),sourceFixture)
 encode:=func(b V2AdvisoryBundle)[]byte{t.Helper();raw,e:=json.Marshal(b);if e!=nil{t.Fatal(e)};return raw}
 publish:=func(expected int,b V2AdvisoryBundle,want bool){t.Helper();ok,e:=publishV2Bundle(ctx,pub,tenant,expected,encode(b));if e!=nil || ok!=want{t.Fatal("publication result",ok,want,e)}}
 publish(0,first,true);publish(0,first,false)
 if ok,e:=publishV2Bundle(ctx,diag,tenant,1,encode(first));e==nil || ok{t.Fatal("diagnostic publisher allowed")}
 if _,e=readStoredV2Advisories(ctx,diag,other,id,"synthetic");e==nil{t.Fatal("other tenant bundle inherited")}
 if _,e=readStoredV2Advisories(ctx,diag,tenant,id,"native");e==nil{t.Fatal("source bundle inherited")}
 body:=SoftwareSnapshot{Source:sourceFixture,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","1.2.3"}},Complete:true}
 b,e:=json.Marshal(sharedSoftware(body));if e!=nil{t.Fatal(e)}
 in:=storage.PostgresInbox{DB:owner}
 if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{Stream:"software",ID:uuid(),CollectedAt:now,Payload:b});e!=nil{t.Fatal(e)}
 q:=worker.Queue{DB:wdb}
 if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
 r,e:=readStoredV2Advisories(ctx,diag,tenant,id,"synthetic")
 if e!=nil || r.Revision!=1 || r.Review.BundleSHA256!=digest(encode(first)) || r.Review.Match.Status!="potential_matches_observed"{t.Fatal("first review mismatch",e)}
 // Re-review the same catalog entries at a newer as-of, increment all
 // component revisions and explicitly remove mappings/risk metadata.
 next:=first
 next.Catalog.Revision=2
 next.Catalog.AsOf=now;next.Catalog.ImportedAt=now
 next.Mapping.Revision=2;next.Mapping.CatalogRevision=2;next.Mapping.ReviewedAt=now
 next.Mapping.Mappings=[]AdvisoryMapping{}
 risk:=*first.Risk;risk.Revision=2;risk.CatalogRevision=2;risk.ReviewedAt=now;risk.Records=[]AdvisoryRiskRecord{};next.Risk=&risk
 if ok,e:=publishV2Bundle(ctx,pub,tenant,1,encode(first));e==nil || ok{t.Fatal("old component revision accepted")}
 nextRaw:=encode(next)
 var wg sync.WaitGroup;results:=make(chan bool,2);errs:=make(chan error,2)
 for i:=0;i<2;i++{wg.Add(1);go func(){defer wg.Done();ok,e:=publishV2Bundle(ctx,pub,tenant,1,nextRaw);results<-ok;errs<-e}()}
 wg.Wait();close(results);close(errs)
 for e:=range errs{if e!=nil{t.Fatal(e)}}
 accepted:=0;for ok:=range results{if ok{accepted++}};if accepted!=1{t.Fatal("concurrent CAS",accepted)}
 r,e=readStoredV2Advisories(ctx,diag,tenant,id,"synthetic")
 if e!=nil || r.Revision!=2 || r.Review.BundleSHA256!=digest(nextRaw) || r.Review.Match.Status!="no_active_reviewed_rules"{t.Fatal("latest review mismatch",e)}
 var count int;var oldSHA string
 if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.advisory_bundle_revision WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=2{t.Fatal("revision count",count,e)}
 if e=owner.QueryRowContext(ctx,"SELECT encode(bundle_sha256,'hex') FROM nexvanta.advisory_bundle_revision WHERE tenant_id=$1 AND revision=1",tenant).Scan(&oldSHA);e!=nil || oldSHA!=digest(encode(first)){t.Fatal("old bundle changed",e)}
 t.Log("V2_ADVISORY_LEDGER immutable_revisions=2 concurrent_cas=true stale_rejected=true exact_digest=true tenant_source_isolation=true role_separation=true")
}
