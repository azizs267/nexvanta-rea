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

func TestPostgresV2SecurityEvaluation(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 pub:=open("nx_test_advisory_publisher","disposable-advisory-only")
 diag:=open("nx_test_diagnostics","disposable-diagnostics-only")
 eval:=open("nx_test_evaluator","disposable-evaluator-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 if e=evaluatorDBAllowed(ctx,eval);e!=nil{t.Fatal(e)}
 if _,e=diag.ExecContext(ctx,"SELECT * FROM nexvanta.claim_security_review()");e==nil{t.Fatal("read-only diagnostic can claim")}
 if _,e=pub.ExecContext(ctx,"SELECT * FROM nexvanta.claim_security_review()");e==nil{t.Fatal("publisher can claim")}
 if _,e=eval.ExecContext(ctx,"SELECT * FROM nexvanta.security_incident");e==nil{t.Fatal("direct incident access allowed")}
 exec:=func(query string,args ...any){t.Helper();if _,e:=owner.ExecContext(ctx,query,args...);e!=nil{t.Fatal(e)}}
 tenant,id:=uuid(),uuid()
 exec("INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant)
 exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,id)
 n:=time.Now().UTC().Truncate(time.Microsecond)
 first:=v2ReviewedBundle(t,n.Add(-time.Minute),sourceFixture)
 publish:=func(expected int,b V2AdvisoryBundle){t.Helper();raw,e:=json.Marshal(b);if e!=nil{t.Fatal(e)}
  if ok,e:=publishV2Bundle(ctx,pub,tenant,expected,raw);e!=nil || !ok{t.Fatal("publication failed",e)}
 }
 publish(0,first)
 q:=worker.Queue{DB:wdb}
 in:=storage.PostgresInbox{DB:owner}
 submit:=func(version string)storage.Receipt{t.Helper()
  at:=time.Now().UTC().Truncate(time.Microsecond)
  p:=SoftwareSnapshot{Source:sourceFixture,Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems",version}}}
  b,e:=json.Marshal(sharedSoftware(p));if e!=nil{t.Fatal(e)}
  r,e:=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"software",CollectedAt:at,Payload:b});if e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
  return r
 }
 prioritize:=func(){exec("UPDATE nexvanta.security_work SET changed_at='2000-01-01T00:00:00Z' WHERE tenant_id=$1",tenant)}
 claim:=func()securityLease{t.Helper();prioritize();j,ok,e:=claimSecurityReview(ctx,eval);if e!=nil || !ok || j.Tenant!=tenant || j.Device!=id || j.Class!="synthetic"{t.Fatal("claim mismatch",e)};return j}
 review:=func(j securityLease)v2SecurityResult{t.Helper();r,e:=readStoredV2Advisories(ctx,eval,j.Tenant,j.Device,j.Class);if e!=nil{t.Fatal(e)};return securityResult(j,r)}
 finish:=func(j securityLease,r v2SecurityResult,want bool){t.Helper();if ok,e:=finishSecurityReview(ctx,eval,j,r);e!=nil || ok!=want{t.Fatal("finish mismatch",ok,want,e)}}
 count:=func(table string,want int){t.Helper();var count int;if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta."+table+" WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=want{t.Fatal(table,count,want,e)}}
 submit("1.2.3")
 j:=claim();r:=review(j)
 if len(r.Priorities)!=1 || r.Revision!=1{t.Fatal("match missing")}
 receipt:=submit("1.2.3")
 finish(j,r,false);count("security_report",0);count("security_incident",0)
 j=claim();r=review(j)
 if r.Receipt==nil || *r.Receipt!=receipt.ID{t.Fatal("inventory receipt mismatch")}
 // Advance catalog while the previous evaluation holds its lease.
 next:=first;next.Catalog.Revision=2;next.Catalog.AsOf=n;next.Catalog.ImportedAt=n
 next.Mapping.Revision=2;next.Mapping.CatalogRevision=2;next.Mapping.ReviewedAt=n
 risk:=*first.Risk;risk.Revision=2;risk.CatalogRevision=2;risk.ReviewedAt=n;next.Risk=&risk
 publish(1,next)
 finish(j,r,false);count("security_report",0);count("security_incident",0)
 j=claim();if j.Revision!=2{t.Fatal("catalog work not discovered")}
 exec("UPDATE nexvanta.security_work SET lease_until=clock_timestamp()-interval '1 second' WHERE tenant_id=$1",tenant)
 recovered:=claim()
 if recovered.Token==j.Token || recovered.Revision!=j.Revision || recovered.Generation!=j.Generation{t.Fatal("lease recovery")}
 r=review(recovered)
 finish(j,r,false);finish(recovered,r,true);finish(recovered,r,false)
 count("security_report",1);count("security_incident",1)
 nextReceipt:=submit("1.2.3");j=claim();r=review(j);finish(j,r,true);count("security_incident",1)
 var opening,last,queue string
 if e=owner.QueryRowContext(ctx,"SELECT opening_receipt::text,last_receipt::text,review_queue FROM nexvanta.security_incident WHERE tenant_id=$1",tenant).Scan(&opening,&last,&queue);e!=nil || opening!=receipt.ID || last!=nextReceipt.ID || queue!="elevated_review"{t.Fatal("incident evidence mismatch",e)}
 submit("1.2.30");j=claim();r=review(j);if r.Status!="no_exact_mapping_match"{t.Fatal("no-match status",r.Status)};finish(j,r,true)
 count("security_incident",1)
 exec("UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,id)
 j=claim();r=review(j);if r.Status!="device_disabled" || r.Receipt!=nil || len(r.Priorities)!=0{t.Fatal("disabled evidence exposed")};finish(j,r,true)
 count("security_incident",1);count("security_report",1)
 t.Log("V2_SECURITY_EVALUATION inventory_fenced=true catalog_fenced=true lease_recovery=true incidents=1 duplicate_suppressed=true no_match_retained=true disabled_retained=true role_separation=true")
}
