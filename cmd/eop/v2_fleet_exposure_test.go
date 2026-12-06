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

func TestPostgresV2FleetExposure(t *testing.T){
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
 exec:=func(query string,args ...any){t.Helper();if _,e:=owner.ExecContext(ctx,query,args...);e!=nil{t.Fatal(e)}}
 tenant,other,overflow:=uuid(),uuid(),uuid()
 for _,v:=range []string{tenant,other,overflow}{exec("INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",v)}
 n:=time.Now().UTC().Truncate(time.Microsecond)
 seed:=exposureFixture(t,n,sourceFixture)
 seed,code:=applyAdvisoryRisk(seed,riskFixture(sourceFixture),n);if code!=200{t.Fatal(code)}
 risk:=seed.AdvisoryRisk[sourceFixture]
 b:=V2AdvisoryBundle{Catalog:seed.AdvisoryCatalogs[sourceFixture],Mapping:seed.AdvisoryMappings[sourceFixture],Risk:&risk}
 bundle,e:=json.Marshal(b);if e!=nil{t.Fatal(e)}
 if ok,e:=publishV2Bundle(ctx,pub,tenant,0,bundle);e!=nil || !ok{t.Fatal("publication",e)}
 q:=worker.Queue{DB:wdb}
 in:=storage.PostgresInbox{DB:owner}
 add:=func(tenant,id string,enabled bool){t.Helper();exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id,enabled) VALUES($1,$2,$3)",tenant,id,enabled)}
 submit:=func(tenant,id,source string,complete bool,at time.Time,versions ...string){
  t.Helper()
  p:=SoftwareSnapshot{Source:source,Complete:complete,Software:[]SoftwareTuple{}}
  for _,v:=range versions{p.Software=append(p.Software,SoftwareTuple{"Demo ERP","Demo Systems",v})}
  body,e:=json.Marshal(sharedSoftware(p));if e!=nil{t.Fatal(e)}
  if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"software",CollectedAt:at,Payload:body});e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker",e)}
 }
 a,bb,c,missing,incomplete,delayed,native,disabled:=uuid(),uuid(),uuid(),uuid(),uuid(),uuid(),uuid(),uuid()
 for _,id:=range []string{a,bb,c,missing,incomplete,delayed,native,disabled}{add(tenant,id,true)}
 submit(tenant,a,sourceFixture,true,n,"1.2.3","1.2.4")
 submit(tenant,bb,sourceFixture,true,n,"1.2.4")
 submit(tenant,c,sourceFixture,true,n,"1.2.30")
 submit(tenant,incomplete,sourceFixture,false,n,"1.2.3")
 submit(tenant,delayed,sourceFixture,true,n.Add(-time.Hour),"1.2.3")
 submit(tenant,native,softwareWindows,true,n,"1.2.3")
 // Both sources on one device; the two reports must never sum counts.
 submit(tenant,a,softwareWindows,true,n,"1.2.3")
 submit(tenant,disabled,sourceFixture,true,n,"1.2.3")
 exec("UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,disabled)
 add(other,a,true);submit(other,a,sourceFixture,true,n,"1.2.3")
 read:=func(tenant,class string)V2FleetExposure{t.Helper();r,e:=readV2FleetExposure(ctx,diag,tenant,class);if e!=nil{t.Fatal(e)};return r}
 r:=read(tenant,"synthetic")
 if r.Status!="partial_rule_assessment" || r.BundleRevision!=1 || r.BundleSHA256!=digest(bundle) || r.Coverage==nil || r.Exposure==nil || r.Priorities==nil{t.Fatal("report unavailable",r.Status)}
 if *r.Coverage!=(ExposureCoverage{Registered:8,Enabled:7,Disabled:1,Missing:2,Incomplete:1,Invalid:1,Eligible:3}){t.Fatal("coverage",r.Coverage)}
 x:=r.Exposure
 if x.Assessed!=3 || x.MatchingDevices!=2 || x.NoMatch!=1 || x.Unassessed!=0 || len(x.CVEs)!=2 || x.CVEs[0]!=(ExposureGroup{"CVE-2099-90001",2}) || x.CVEs[1]!=(ExposureGroup{"CVE-2099-90002",1}) || len(x.Products)!=1 || x.Products[0].MatchingDevices!=2{t.Fatal("group counts",x)}
 p:=r.Priorities.Items
 if len(p)!=2 || p[0].Queue!="urgent_review" || p[0].MatchingDevices!=1 || p[1].Queue!="elevated_review" || p[1].MatchingDevices!=2{t.Fatal("priority order",p)}
 r=read(tenant,"native")
 if r.BundleRevision!=0 || r.Exposure.Status!="no_catalog" || r.Coverage.Eligible!=2 || r.Exposure.Unassessed!=2 || r.Exposure.Assessed!=0{t.Fatal("native scope mixed")}
 r=read(other,"synthetic")
 if r.BundleRevision!=0 || r.Coverage.Registered!=1 || r.Exposure.Unassessed!=1 || r.Exposure.MatchingDevices!=0{t.Fatal("tenant scope mixed")}
 exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id) SELECT $1,gen_random_uuid() FROM generate_series(1,257)",overflow)
 r=read(overflow,"synthetic")
 if r.Status!="scan_limit_exceeded" || r.RegisteredLowerBound!=257 || r.Coverage!=nil || r.Exposure!=nil || r.Priorities!=nil{t.Fatal("partial cohort presented")}
 r=read(uuid(),"synthetic")
 if r.Status!="empty_or_unknown" || r.Coverage!=nil{t.Fatal("unknown cohort presented")}
 if _,e=readV2FleetExposure(ctx,pub,tenant,"synthetic");e==nil{t.Fatal("publisher cohort read allowed")}
 if _,e=pub.ExecContext(ctx,"SELECT * FROM nexvanta.advisory_cohort_evidence($1,'synthetic')",tenant);e==nil{t.Fatal("publisher function access allowed")}
 t.Log("V2_FLEET_EXPOSURE registered=8 assessed=3 matching=2 no_match=1 distinct_groups=true coverage_partition=true source_isolation=true tenant_scope=true overflow_suppressed=true")
}
