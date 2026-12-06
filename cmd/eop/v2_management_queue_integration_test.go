package main

import (
 "context"
 "database/sql"
 "fmt"
 "net/url"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/managementqueue"
 "github.com/lib/pq"
)

// Invoked by the existing schema-18 manager lifecycle integration test.
// Uses disposable, independently authenticated logins, not SET SESSION
// AUTHORIZATION on an owner connection. No new migration or CI permissions.
func testManagementQueuePostgres(t *testing.T, owner *sql.DB, u *url.URL) {
 t.Helper()
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
 defer cancel()
 tenantA,tenantB:=uuid(),uuid()
 suffix:=strings.ReplaceAll(uuid(),"-","")
 type login struct{ name,role,tenant,password string }
 manager:=login{"nx_queue_m_"+suffix,"manager",tenantA,uuid()}
 technician:=login{"nx_queue_t_"+suffix,"technician",tenantB,uuid()}
 viewer:=login{"nx_queue_v_"+suffix,"viewer",tenantA,uuid()}
 unbound:=login{"nx_queue_u_"+suffix,"manager","",uuid()}
 logins:=[]login{manager,technician,viewer,unbound}
 tx,e:=owner.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)}
 defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,e:=tx.ExecContext(ctx,q,args...);e!=nil{t.Fatal(e)}}
 for _,v:=range logins{
  exec("CREATE ROLE "+pq.QuoteIdentifier(v.name)+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD "+pq.QuoteLiteral(v.password))
  exec("GRANT "+pq.QuoteIdentifier("nexvanta_"+v.role)+" TO "+pq.QuoteIdentifier(v.name))
 }
 exec("INSERT INTO nexvanta.tenant(tenant_id) VALUES($1),($2)",tenantA,tenantB)
 for _,v:=range logins{
  if v.tenant!=""{exec("INSERT INTO nexvanta.tenant_principal(role_oid,role_name,tenant_id,access_role) SELECT oid,rolname,$1,$2 FROM pg_roles WHERE rolname=$3",v.tenant,v.role,v.name)}
 }
 exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id,enabled) SELECT $1,('00000000-0000-0000-0000-'||lpad(to_hex(i),12,'0'))::uuid,i<>26 FROM generate_series(1,26) i",tenantA)
 shared:="00000000-0000-0000-0000-000000000001"
 exec("INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenantB,shared)
 for _,table:=range []string{"diagnostic_work","security_work"}{
  exec("INSERT INTO nexvanta."+table+"(tenant_id,device_id,source_class,generation) SELECT e.tenant_id,e.device_id,s.source_class,2 FROM nexvanta.endpoint e CROSS JOIN (VALUES('native'),('synthetic')) s(source_class) WHERE e.tenant_id=$1",tenantA)
  exec("INSERT INTO nexvanta."+table+"(tenant_id,device_id,source_class,generation) VALUES($1,$2,'native',9)",tenantB,shared)
 }
 // Seed retained warning records only, not qualifying diagnostic evidence.
 disabled:="00000000-0000-0000-0000-00000000001a"
 exec("INSERT INTO nexvanta.warning_incident(tenant_id,device_id,source_class,rule,opened_at,opening_generation,last_qualifying_generation,opening_signal,last_signal) VALUES($1,$2,'native','EW-RESTART',clock_timestamp(),1,1,'{}','{}'),($1,$2,'synthetic','EW-APP',clock_timestamp(),1,1,'{}','{}'),($1,$3,'native','EW-RAM',clock_timestamp(),1,1,'{}','{}')",tenantA,shared,disabled)
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 // Explicit cleanup of the committed disposable fixture, even on t.Fatal.
 // Run with a fresh timeout; close test connections before dropping roles.
 defer func(){
  c,stop:=context.WithTimeout(context.Background(),20*time.Second);defer stop()
  clean,e:=owner.BeginTx(c,nil);if e!=nil{t.Error("management fixture cleanup",e);return};defer clean.Rollback()
  for _,table:=range []string{"warning_incident","diagnostic_work","security_work","tenant_principal","endpoint","tenant"}{
   if _,e=clean.ExecContext(c,"DELETE FROM nexvanta."+table+" WHERE tenant_id IN ($1,$2)",tenantA,tenantB);e!=nil{t.Error("management fixture cleanup",table,e);return}
  }
  for _,v:=range logins{if _,e=clean.ExecContext(c,"DROP ROLE "+pq.QuoteIdentifier(v.name));e!=nil{t.Error("management fixture role cleanup",e);return}}
  if e=clean.Commit();e!=nil{t.Error("management fixture cleanup",e)}
 }()
 open:=func(v login)*sql.DB{
  t.Helper();dsn:=*u;dsn.User=url.UserPassword(v.name,v.password)
  db,e:=sql.Open("postgres",dsn.String());if e!=nil{t.Fatal(e)}
  db.SetMaxOpenConns(1);db.SetMaxIdleConns(1)
  if e=db.PingContext(ctx);e!=nil{db.Close();t.Fatal("fixture login failed",e)}
  return db
 }
 m:=open(manager);defer m.Close()
 tech:=open(technician);defer tech.Close()
 v:=open(viewer);defer v.Close()
 un:=open(unbound);defer un.Close()
 deny:=func(db *sql.DB,kind string){t.Helper();p,e:=managementqueue.Read(ctx,db,kind,nil);if e==nil||len(p.Rows)!=0{t.Fatal("unauthorized queue read",kind,p,e)}}
 for _,kind:=range []string{"reliability","security"}{
  first,e:=managementqueue.Read(ctx,m,kind,nil);if e!=nil||len(first.Rows)!=50||first.Next==nil{t.Fatal("first page",kind,first,e)}
  second,e:=managementqueue.Read(ctx,m,kind,first.Next);if e!=nil||len(second.Rows)!=2||second.Next!=nil{t.Fatal("second page",kind,second,e)}
  all:=append(append([]managementqueue.Row(nil),first.Rows...),second.Rows...)
  for i,r:=range all{
   expected:=fmt.Sprintf("00000000-0000-0000-0000-%012x",i/2+1)
   source:="native";if i%2==1{source="synthetic"}
   state:="evaluation_pending";if kind=="security"{state="catalog_unavailable"};if i>=50{state="device_disabled"}
   if r.Device!=expected||r.Source!=source||r.Generation!=2||r.State!=state||r.EvaluatedAt!=nil{t.Fatal("incorrect scope",kind,i,r)}
  }
  own,e:=managementqueue.Read(ctx,tech,kind,nil);if e!=nil||len(own.Rows)!=1||own.Next!=nil||own.Rows[0].Device!=shared||own.Rows[0].Generation!=9||own.Rows[0].Source!="native"{t.Fatal("tenant isolation",kind,own,e)}
  empty,e:=managementqueue.Read(ctx,tech,kind,&managementqueue.Cursor{Device:shared,Source:"native"});if e!=nil||len(empty.Rows)!=0||empty.Next!=nil{t.Fatal("tenant cursor",kind,empty,e)}
  deny(v,kind);deny(un,kind);deny(owner,kind)
 }
 // Retained incidents remain separate from current evidence; the same UUID
 // in the technician tenant must not reveal either manager-owned record.
 inc,e:=managementqueue.ReadIncidents(ctx,m,shared,"reliability",nil)
 if e!=nil||!inc.Enabled||len(inc.Rows)!=2||inc.Rows[0].Issue!="EW-RESTART"||inc.Rows[0].Source!="native"||inc.Rows[1].Issue!="EW-APP"||inc.Rows[1].Source!="synthetic"||inc.Next!=nil{t.Fatal("incident source separation",inc,e)}
 for _,row:=range inc.Rows{if row.State!="evaluation_pending"||row.Observation!="unavailable"||row.Stage!="proposed"||row.Reassessment!="not_requested"{t.Fatal("retained record represented as current",row)}}
 off,e:=managementqueue.ReadIncidents(ctx,m,disabled,"reliability",nil)
 if e!=nil||off.Enabled||len(off.Rows)!=1||off.Rows[0].State!="device_disabled"||off.Rows[0].Observation!="unavailable"{t.Fatal("disabled retained incident",off,e)}
 empty,e:=managementqueue.ReadIncidents(ctx,tech,shared,"reliability",nil)
 if e!=nil||len(empty.Rows)!=0||!empty.Enabled{t.Fatal("same UUID incident leaked",empty,e)}
 for _,kind:=range []string{"reliability","security"}{
  _,foreign:=managementqueue.ReadIncidents(ctx,tech,disabled,kind,nil)
  _,missing:=managementqueue.ReadIncidents(ctx,tech,"ffffffff-ffff-ffff-ffff-ffffffffffff",kind,nil)
  if foreign==nil||missing==nil||foreign.Error()!=missing.Error(){t.Fatal("endpoint existence disclosed",foreign,missing)}
  for _,db:=range []*sql.DB{v,un,owner}{if p,e:=managementqueue.ReadIncidents(ctx,db,shared,kind,nil);e==nil||len(p.Rows)!=0{t.Fatal("unauthorized incident read",p,e)}}
 }
 sec,e:=managementqueue.ReadIncidents(ctx,m,shared,"security",nil)
 if e!=nil||len(sec.Rows)!=0||sec.Next!=nil{t.Fatal("empty security incident list",sec,e)}
 t.Log("V2_MANAGEMENT_INCIDENTS warning_records=2 source_isolation=true disabled_retained=true same_uuid_isolation=true missing_foreign_equivalent=true unauthorized_denied=true security_empty=true")
 // Session role changes, caller GUCs, mixed grants and revoked bindings cannot
 // switch the adapter to a different tenant or elevate its authority.
 if _,e=m.ExecContext(ctx,"SET nexvanta.tenant_id="+pq.QuoteLiteral(tenantB));e!=nil{t.Fatal(e)}
 p,e:=managementqueue.Read(ctx,m,"reliability",nil);if e!=nil||len(p.Rows)!=50||p.Rows[0].Generation!=2{t.Fatal("GUC tenant switch",p,e)}
 if _,e=m.ExecContext(ctx,"SET ROLE nexvanta_manager");e!=nil{t.Fatal(e)}
 deny(m,"reliability")
 if _,e=m.ExecContext(ctx,"RESET ROLE");e!=nil{t.Fatal(e)}
 if _,e=owner.ExecContext(ctx,"GRANT nexvanta_viewer TO "+pq.QuoteIdentifier(manager.name));e!=nil{t.Fatal(e)}
 deny(m,"security")
 if _,e=owner.ExecContext(ctx,"UPDATE nexvanta.tenant_principal SET enabled=false WHERE role_name=$1",technician.name);e!=nil{t.Fatal(e)}
 deny(tech,"reliability")
 t.Log("V2_MANAGEMENT_QUEUE real_logins=true tenant_isolation=true same_device_uuid=true pages=50+2 source_isolation=true viewer_denied=true unbound_denied=true owner_denied=true mixed_role_denied=true revoked_denied=true guc_ignored=true set_role_denied=true")
}
