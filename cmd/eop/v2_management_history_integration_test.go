package main

import (
 "context"
 "database/sql"
 "net/url"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/managementqueue"
 "github.com/lib/pq"
)

// Exercise the same persisted action outcomes as the security maintenance
// regression, using an independent disposable tenant-bound login.
func testManagementHistoryPostgres(t *testing.T,owner *sql.DB,u *url.URL,tenant,id,cve string,enabled bool){
 t.Helper()
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 name:="nx_hist_"+strings.ReplaceAll(uuid(),"-","");pw:=uuid()
 tx,e:=owner.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)};defer tx.Rollback()
 exec:=func(q string,args ...any){t.Helper();if _,e:=tx.ExecContext(ctx,q,args...);e!=nil{t.Fatal(e)}}
 exec("CREATE ROLE "+pq.QuoteIdentifier(name)+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS PASSWORD "+pq.QuoteLiteral(pw))
 exec("GRANT nexvanta_manager TO "+pq.QuoteIdentifier(name))
 exec("INSERT INTO nexvanta.tenant_principal(role_oid,role_name,tenant_id,access_role) SELECT oid,rolname,$1,'manager' FROM pg_roles WHERE rolname=$2",tenant,name)
 if e=tx.Commit();e!=nil{t.Fatal(e)}
 defer func(){
  cleanCtx,stop:=context.WithTimeout(context.Background(),10*time.Second);defer stop()
  clean,e:=owner.BeginTx(cleanCtx,nil);if e!=nil{t.Error("history fixture cleanup",e);return};defer clean.Rollback()
  if _,e=clean.ExecContext(cleanCtx,"DELETE FROM nexvanta.tenant_principal WHERE role_name=$1",name);e!=nil{t.Error("history fixture cleanup",e);return}
  if _,e=clean.ExecContext(cleanCtx,"DROP ROLE "+pq.QuoteIdentifier(name));e!=nil{t.Error("history fixture cleanup",e);return}
  if e=clean.Commit();e!=nil{t.Error("history fixture cleanup",e)}
 }()
 dsn:=*u;dsn.User=url.UserPassword(name,pw)
 db,e:=sql.Open("postgres",dsn.String());if e!=nil{t.Fatal(e)};defer db.Close();db.SetMaxOpenConns(1)
 if e=db.PingContext(ctx);e!=nil{t.Fatal("history fixture login",e)}
 key:=managementqueue.IncidentCursor{Source:"synthetic",Issue:cve}
 incidents,e:=managementqueue.ReadIncidents(ctx,db,id,"security",nil)
 if e!=nil||incidents.Enabled!=enabled||len(incidents.Rows)!=1||incidents.Next!=nil{t.Fatal("populated security review",incidents,e)}
 row:=incidents.Rows[0]
 state,observation,reassessment:="device_disabled","unavailable","evaluation_unavailable"
 if enabled{state,observation,reassessment="evaluated_recently","no_current_match_unverified","catalog_changed_review_required"}
 if row.IncidentCursor!=key||row.Revision!=4||row.Stage!="awaiting_reassessment"||row.State!=state||row.Observation!=observation||row.Reassessment!=reassessment{t.Fatal("security incident context",row)}
 h,e:=managementqueue.ReadHistory(ctx,db,id,"security",key)
 if e!=nil||h.Enabled!=enabled||len(h.Rows)!=2||h.IncidentCursor!=key{t.Fatal("historical observations",h,e)}
 for i,outcome:=range []string{"potential_match_persists","no_current_match_unverified"}{
  row:=h.Rows[i]
  if row.Revision!=4||row.Outcome!=outcome||row.CatalogRevision==nil||*row.CatalogRevision!=2||row.BaselineGeneration==nil||row.EvaluationGeneration==nil||*row.EvaluationGeneration<=*row.BaselineGeneration{t.Fatal("history baseline",row)}
 }
 other,e:=managementqueue.ReadHistory(ctx,db,id,"security",managementqueue.IncidentCursor{Source:"native",Issue:cve})
 if e!=nil||len(other.Rows)!=0{t.Fatal("history source isolation",other,e)}
 if _,e=managementqueue.ReadHistory(ctx,owner,id,"security",key);e==nil{t.Fatal("owner history allowed")}
 if _,e=managementqueue.ReadHistory(ctx,db,"ffffffff-ffff-ffff-ffff-ffffffffffff","security",key);e==nil{t.Fatal("unknown endpoint history allowed")}
 t.Logf("V2_MANAGEMENT_HISTORY enabled=%t security_incidents=1 observations=2 action_revisions=1 baseline_catalog=2 source_isolation=true owner_denied=true missing_denied=true",enabled)
}
