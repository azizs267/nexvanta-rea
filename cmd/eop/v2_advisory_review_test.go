package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "net/url"
 "os"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/storage"
 "eop.local/s1lab/internal/worker"
)

func v2ReviewedBundle(t *testing.T,n time.Time,source string)V2AdvisoryBundle{
 t.Helper()
 s,m:=mappingFixture(t,n,source)
 s,code:=applyAdvisoryMappings(s,m,n);if code!=200{t.Fatal("mapping fixture",code)}
 s,code=applyAdvisoryRisk(s,riskFixture(source),n);if code!=200{t.Fatal("risk fixture",code)}
 risk:=s.AdvisoryRisk[source]
 return V2AdvisoryBundle{Catalog:s.AdvisoryCatalogs[source],Mapping:s.AdvisoryMappings[source],Risk:&risk}
}

func TestV2AdvisoryBundleStrictness(t *testing.T){
 b:=v2ReviewedBundle(t,time.Now().UTC(),sourceFixture)
 raw,e:=json.Marshal(b);if e!=nil{t.Fatal(e)}
 if _,e=decodeV2AdvisoryBundle(raw);e!=nil{t.Fatal(e)}
 for _,bad:=range []string{
  strings.Replace(string(raw),`"catalog":{`,`"catalog":{"revision":1,`,1),
  strings.Replace(string(raw),`"catalog":{`,`"catalog":{"Revision":1,`,1),
  strings.Replace(string(raw),`"actor":"lab-admin"`,`"actor":null`,1),
  strings.Replace(string(raw),`"catalog":{`,`"catalog":{"extra":0,`,1),
 }{if _,e=decodeV2AdvisoryBundle([]byte(bad));e==nil{t.Fatal("invalid bundle accepted")}}
 b.Risk=nil;raw,_=json.Marshal(b)
 if _,e=decodeV2AdvisoryBundle(raw);e!=nil{t.Fatal("optional risk rejected",e)}
}

func TestPostgresV2AdvisoryReview(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 diag:=open("nx_test_diagnostics","disposable-diagnostics-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 tenant,other,id:=uuid(),uuid(),uuid()
 for _,v:=range []string{tenant,other}{
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",v);e!=nil{t.Fatal(e)}
  if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",v,id);e!=nil{t.Fatal(e)}
 }
 q:=worker.Queue{DB:wdb}
 in:=storage.PostgresInbox{DB:owner}
 submit:=func(src,version string,complete bool,at time.Time)storage.Receipt{
  t.Helper();body:=SoftwareSnapshot{Source:src,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems",version}},Complete:complete}
  b,e:=json.Marshal(sharedSoftware(body));if e!=nil{t.Fatal(e)}
  r,e:=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{Stream:"software",ID:uuid(),CollectedAt:at,Payload:b});if e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker failed",e)}
  return r
 }
 now:=time.Now().UTC().Truncate(time.Microsecond)
 bundle:=v2ReviewedBundle(t,now,sourceFixture)
 encode:=func(b V2AdvisoryBundle)[]byte{t.Helper();raw,e:=json.Marshal(b);if e!=nil{t.Fatal(e)};return raw}
 read:=func(tenant,class string,b V2AdvisoryBundle,want string)V2AdvisoryReview{
  t.Helper();r,e:=readV2Advisories(ctx,diag,tenant,id,class,encode(b))
  if e!=nil || r.Match.Status!=want{t.Fatal("review status",r.Match.Status,want,e)}
  return r
 }
 read(tenant,"synthetic",bundle,"inventory_missing")
 receipt:=submit(sourceFixture,"1.2.3",true,now)
 r:=read(tenant,"synthetic",bundle,"potential_matches_observed")
 if r.Inventory==nil || r.Inventory.ReceiptID!=receipt.ID || r.BundleSHA256!=digest(encode(bundle)) || len(r.Match.Matches)!=1 || len(r.Priorities)!=1 || r.Priorities[0].Queue!="elevated_review"{t.Fatal("exact match or provenance failed")}
 if _,e=readV2Advisories(ctx,owner,tenant,id,"synthetic",encode(bundle));e==nil{t.Fatal("owner login allowed")}
 if _,e=readV2Advisories(ctx,diag,tenant,id,"native",encode(bundle));e==nil{t.Fatal("synthetic bundle allowed for native")}
 read(other,"synthetic",bundle,"inventory_missing")
 native:=v2ReviewedBundle(t,now,advisoryCurated)
 read(tenant,"native",native,"inventory_missing")
 // Native-labeled synthetic test registration, not actual native observation.
 submit(softwareWindows,"1.2.30",true,time.Now().UTC().Truncate(time.Microsecond))
 read(tenant,"native",native,"no_exact_mapping_match")
 read(tenant,"synthetic",bundle,"potential_matches_observed")
 stale:=v2ReviewedBundle(t,now.Add(-25*time.Hour),sourceFixture)
 read(tenant,"synthetic",stale,"catalog_stale_or_invalid")
 changed:=bundle;changed.Mapping.CatalogRevision++
 read(tenant,"synthetic",changed,"catalog_revision_changed")
 empty:=bundle;empty.Mapping.Mappings=[]AdvisoryMapping{}
 read(tenant,"synthetic",empty,"no_active_reviewed_rules")
 unknown:=bundle;unknown.Risk=nil
 r=read(tenant,"synthetic",unknown,"potential_matches_observed")
 if len(r.Priorities)!=1 || r.Priorities[0].Queue!="evidence_review"{t.Fatal("missing risk treated as safe")}
 submit(sourceFixture,"1.2.3",false,time.Now().UTC().Truncate(time.Microsecond))
 read(tenant,"synthetic",bundle,"inventory_incomplete")
 if _,e=owner.ExecContext(ctx,"UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,id);e!=nil{t.Fatal(e)}
 r=read(tenant,"synthetic",bundle,"device_disabled");if r.Inventory!=nil || len(r.Priorities)!=0{t.Fatal("disabled evidence exposed")}
 t.Log("V2_ADVISORY_REVIEW exact_match=true risk_priority=true source_isolation=true tenant_scope=true stale_catalog=true incomplete_inventory=true disabled=true")
}
