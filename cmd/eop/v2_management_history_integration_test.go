package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "net/http"
 "net/http/httptest"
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
 // Exercise real DB-backed HTTP responses with a fixture resolver, not a
 // deployed HTTP listener or production authentication.
 releases:=0
 handler,e:=managementqueue.NewInvestigationHandler(func(_ context.Context,r *http.Request)(*sql.DB,func(),error){
  return db,func(){releases++},nil
 })
 if e!=nil{t.Fatal(e)}
 request:=func(path string,query url.Values)*httptest.ResponseRecorder{
  t.Helper();w:=httptest.NewRecorder()
  handler.ServeHTTP(w,httptest.NewRequest("GET",path+"?"+query.Encode(),nil))
  if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("cache policy")}
  return w
 }
 q:=url.Values{"device":{id},"kind":{"security"}}
 w:=request(managementqueue.IncidentsPath,q)
 var ip managementqueue.IncidentPage
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&ip)!=nil||len(ip.Rows)!=1||ip.Enabled!=enabled||ip.Rows[0].IncidentCursor!=key{t.Fatal("HTTP incident response",w.Code,w.Body.String())}
 q.Set("source",key.Source);q.Set("issue",key.Issue)
 w=request(managementqueue.HistoryPath,q)
 var hp managementqueue.History
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&hp)!=nil||len(hp.Rows)!=2||hp.Enabled!=enabled||hp.IncidentCursor!=key{t.Fatal("HTTP history response",w.Code,w.Body.String())}
 for _,field:=range []string{"baseline_receipt","evidence_receipt","tenant_id","assignee","actor"}{if strings.Contains(w.Body.String(),field){t.Fatal("HTTP response disclosed",field)}}
 q.Set("device","ffffffff-ffff-ffff-ffff-ffffffffffff")
 w=request(managementqueue.HistoryPath,q)
 if w.Code!=503||strings.Contains(w.Body.String(),"endpoint unavailable")||releases!=3{t.Fatal("HTTP missing scope or release",w.Code,w.Body.String(),releases)}
 t.Logf("V2_MANAGEMENT_INVESTIGATION_HTTP enabled=%t incident_rows=1 history_rows=2 no_store=true missing_generic=true release_count=3",enabled)
 // Render authorized HTML from actual retained DB rows; no public server.
 dashReleases:=0
 dash,e:=managementqueue.NewDashboardHandler(func(context.Context,*http.Request)(*sql.DB,func(),error){
  return db,func(){dashReleases++},nil
 })
 if e!=nil{t.Fatal(e)}
 render:=func(q url.Values,status int,contains ...string){
  t.Helper();w:=httptest.NewRecorder();dash.ServeHTTP(w,httptest.NewRequest("GET",managementqueue.DashboardPath+"?"+q.Encode(),nil))
  if w.Code!=status||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("X-Frame-Options")!="DENY"{t.Fatal("dashboard response",w.Code,w.Body.String())}
  for _,s:=range contains{if !strings.Contains(w.Body.String(),s){t.Fatal("dashboard missing",s)}}
  for _,s:=range []string{"baseline_receipt","evidence_receipt","<script","tenant_id"}{if strings.Contains(w.Body.String(),s){t.Fatal("dashboard disclosed",s)}}
 }
 render(url.Values{"view":{"queue"},"kind":{"security"}},200,id,"review scopes")
 render(url.Values{"view":{"incidents"},"kind":{"security"},"device":{id}},200,cve,state,observation)
 render(url.Values{"view":{"history"},"kind":{"security"},"device":{id},"source":{"synthetic"},"issue":{cve}},200,"potential_match_persists","no_current_match_unverified","Historical evidence is not current endpoint health")
 render(url.Values{"view":{"incidents"},"kind":{"security"},"device":{"ffffffff-ffff-ffff-ffff-ffffffffffff"}},503,"Management view unavailable")
 if dashReleases!=4{t.Fatal("dashboard resource release",dashReleases)}
 t.Logf("V2_MANAGEMENT_DASHBOARD enabled=%t queue=true incidents=true history=true missing_generic=true release_count=4",enabled)
 // Trusted fixture issuer simulates the upstream identity mapping. The
 // broker itself checks the actual authenticated PostgreSQL principal.
 var oid int64
 if e=owner.QueryRowContext(ctx,"SELECT oid::bigint FROM pg_roles WHERE rolname=$1",name).Scan(&oid);e!=nil{t.Fatal(e)}
 principal:=managementqueue.Principal{Tenant:tenant,Login:name,Role:"manager",OID:oid}
 brokerReleases:=0
 broker,e:=managementqueue.NewSessionBroker(func(_ context.Context,_ managementqueue.Principal)(*sql.DB,func(),error){
  return db,func(){brokerReleases++},nil
 })
 if e!=nil{t.Fatal(e)}
 cookie,e:=broker.Issue(principal);if e!=nil{t.Fatal(e)}
 sessionDash,e:=managementqueue.NewDashboardHandler(broker.Resolve);if e!=nil{t.Fatal(e)}
 secureRequest:=func(c *http.Cookie,want int){
  t.Helper()
  q:=url.Values{"view":{"history"},"kind":{"security"},"device":{id},"source":{"synthetic"},"issue":{cve}}
  req:=httptest.NewRequest("GET","https://localhost"+managementqueue.DashboardPath+"?"+q.Encode(),nil);req.AddCookie(c)
  w:=httptest.NewRecorder();sessionDash.ServeHTTP(w,req)
  if w.Code!=want||w.Header().Get("Cache-Control")!="no-store"{t.Fatal("session dashboard",w.Code,w.Body.String())}
  if want==200&&!strings.Contains(w.Body.String(),"potential_match_persists"){t.Fatal("missing session-bound history")}
 }
 secureRequest(cookie,200)
 wrong:=principal;wrong.Tenant="ffffffff-ffff-ffff-ffff-ffffffffffff"
 bad,e:=broker.Issue(wrong);if e!=nil{t.Fatal(e)}
 secureRequest(bad,401)
 if !broker.Revoke(cookie.Value){t.Fatal("session revoke")}
 secureRequest(cookie,401)
 if brokerReleases!=2{t.Fatal("session release count",brokerReleases)}
 t.Logf("V2_MANAGEMENT_SESSION enabled=%t actual_db_binding=true wrong_tenant_denied=true revoked_denied=true release_count=2",enabled)
 t.Logf("V2_MANAGEMENT_HISTORY enabled=%t security_incidents=1 observations=2 action_revisions=1 baseline_catalog=2 source_isolation=true owner_denied=true missing_denied=true",enabled)
}
