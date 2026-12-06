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

func TestPostgresV2SecurityMaintenance(t *testing.T){
 raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
 if raw==""{t.Skip("disposable PostgreSQL not configured")}
 u,e:=url.Parse(raw)
 if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable database required")}
 owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal(e)};defer owner.Close()
 open:=func(name,pw string)*sql.DB{t.Helper();v:=*u;v.User=url.UserPassword(name,pw);db,e:=sql.Open("postgres",v.String());if e!=nil{t.Fatal(e)};t.Cleanup(func(){db.Close()});return db}
 eval:=open("nx_test_evaluator","disposable-evaluator-only")
 pub:=open("nx_test_advisory_publisher","disposable-advisory-only")
 wdb:=open("nx_test_worker","disposable-worker-only")
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 exec:=func(query string,args ...any){t.Helper();if _,e:=owner.ExecContext(ctx,query,args...);e!=nil{t.Fatal(e)}}
 var tenant,id,cve string
 if e=owner.QueryRowContext(ctx,"SELECT tenant_id::text,device_id::text,cve FROM nexvanta.security_incident").Scan(&tenant,&id,&cve);e!=nil{t.Fatal(e)}
 as:=func(role string,fn func(*sql.Tx)){t.Helper()
  tx,e:=owner.BeginTx(ctx,nil);if e!=nil{t.Fatal(e)};defer tx.Rollback()
  switch role{case "manager","technician","viewer":default:t.Fatal("unknown test role")}
  if _,e=tx.ExecContext(ctx,"SET LOCAL SESSION AUTHORIZATION nx_test_"+role);e!=nil{t.Fatal(e)}
  fn(tx);if e=tx.Commit();e!=nil{t.Fatal(e)}
 }
 transition:=func(role,action string,rev int,assignee any,want bool){t.Helper();as(role,func(tx *sql.Tx){
  var ok bool
  if e:=tx.QueryRowContext(ctx,"SELECT nexvanta.transition_security_incident($1,'synthetic',$2,$3,$4,$5::name)",id,cve,rev,action,assignee).Scan(&ok);e!=nil || ok!=want{t.Fatal("transition",action,ok,want,e)}
 })}
 read:=func(wantState,wantMatch,wantReassessment string){t.Helper();as("manager",func(tx *sql.Tx){
  var state,match,reassessment string
  if e:=tx.QueryRowContext(ctx,"SELECT review_state,current_match,reassessment FROM nexvanta.review_security_incidents($1,NULL,NULL)",id).Scan(&state,&match,&reassessment);e!=nil || state!=wantState || match!=wantMatch || reassessment!=wantReassessment{t.Fatal("review",state,match,reassessment,wantState,wantMatch,wantReassessment,e)}
 })}
 as("technician",func(tx *sql.Tx){var count int;if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_security_incidents($1,NULL,NULL)",id).Scan(&count);e!=nil || count!=0{t.Fatal("cross tenant review",e)}})
 transition("technician","start",0,nil,false)
 exec("UPDATE nexvanta.tenant_principal SET tenant_id=$1,enabled=true WHERE role_name IN ('nx_test_manager','nx_test_technician')",tenant)
 exec("UPDATE nexvanta.endpoint SET enabled=true WHERE tenant_id=$1 AND device_id=$2",tenant,id)
 q:=worker.Queue{DB:wdb};in:=storage.PostgresInbox{DB:owner}
 submit:=func(version string){t.Helper()
  at:=time.Now().UTC().Truncate(time.Microsecond)
  p:=SoftwareSnapshot{Source:sourceFixture,Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems",version}}}
  b,e:=json.Marshal(sharedSoftware(p));if e!=nil{t.Fatal(e)}
  if _,e=in.Accept(ctx,storage.Identity{TenantID:tenant,DeviceID:id},storage.Submission{ID:uuid(),Stream:"software",CollectedAt:at,Payload:b});e!=nil{t.Fatal(e)}
  if ok,e:=q.Step(ctx);e!=nil || !ok{t.Fatal("worker",e)}
 }
 evaluate:=func(){t.Helper();exec("UPDATE nexvanta.security_work SET changed_at='2000-01-01T00:00:00Z' WHERE tenant_id=$1",tenant)
  if ok,e:=evaluateSecurityReview(ctx,eval);e!=nil || !ok{t.Fatal("evaluation",e)}
 }
 submit("1.2.3");evaluate()
 read("evaluated_recently","potential_match_at_evaluation","not_requested")
 transition("technician","start",0,nil,false)
 transition("manager","acknowledge",0,nil,true)
 transition("manager","acknowledge",0,nil,false)
 transition("manager","assign",1,"nx_test_viewer",false)
 transition("manager","assign",1,"nx_test_technician",true)
 transition("technician","start",2,nil,true)
 transition("technician","record_action",3,nil,true)
 read("evaluation_pending","unavailable","evaluation_unavailable")
 evaluate()
 read("evaluated_recently","potential_match_at_evaluation","awaiting_post_action_inventory")
 knowledge:=func(want int){t.Helper();var count int
  if e:=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.security_action_observation WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=want{t.Fatal("knowledge observation count",count,want,e)}
 }
 knowledge(0)
 submit("1.2.3");evaluate()
 read("evaluated_recently","potential_match_at_evaluation","potential_match_persists")
 knowledge(1)
 var firstEvidence string
 if e=owner.QueryRowContext(ctx,"SELECT evidence_receipt::text FROM nexvanta.security_action_observation WHERE tenant_id=$1 AND outcome='potential_match_persists'",tenant).Scan(&firstEvidence);e!=nil{t.Fatal(e)}
 submit("1.2.3");evaluate();knowledge(1)
 var retainedEvidence string
 if e=owner.QueryRowContext(ctx,"SELECT evidence_receipt::text FROM nexvanta.security_action_observation WHERE tenant_id=$1 AND outcome='potential_match_persists'",tenant).Scan(&retainedEvidence);e!=nil || retainedEvidence!=firstEvidence{t.Fatal("first evidence overwritten",e)}
 submit("1.2.30");evaluate()
 read("evaluated_recently","no_current_match_unverified","no_current_match_unverified")
 knowledge(2)
 // A newer catalog cannot establish same-rule post-maintenance comparison.
 v,e:=loadV2Bundle(ctx,pub,tenant,sourceFixture);if e!=nil{t.Fatal(e)}
 b,e:=decodeV2AdvisoryBundle(v.Raw);if e!=nil{t.Fatal(e)}
 now:=time.Now().UTC().Truncate(time.Microsecond)
 b.Catalog.Revision++;b.Catalog.AsOf=now;b.Catalog.ImportedAt=now
 b.Mapping.Revision++;b.Mapping.CatalogRevision=b.Catalog.Revision;b.Mapping.ReviewedAt=now
 b.Risk.Revision++;b.Risk.CatalogRevision=b.Catalog.Revision;b.Risk.ReviewedAt=now
 body,e:=json.Marshal(b);if e!=nil{t.Fatal(e)}
 if ok,e:=publishV2Bundle(ctx,pub,tenant,2,body);e!=nil || !ok{t.Fatal("catalog advance",e)}
 read("evaluation_pending","unavailable","evaluation_unavailable")
 evaluate()
 read("evaluated_recently","no_current_match_unverified","catalog_changed_review_required")
 knowledge(2)
 t.Run("management_history_enabled",func(t *testing.T){testManagementHistoryPostgres(t,owner,u,tenant,id,cve,true)})
 as("manager",func(tx *sql.Tx){var count int
  if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_incident_knowledge($1,'security','synthetic',$2) WHERE action_revision=4 AND baseline_catalog_revision=2 AND evidence_receipt<>baseline_receipt AND outcome IN ('potential_match_persists','no_current_match_unverified')",id,cve).Scan(&count);e!=nil || count!=2{t.Fatal("historical knowledge scope",count,e)}
  if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_incident_knowledge($1,'security','native',$2)",id,cve).Scan(&count);e!=nil || count!=0{t.Fatal("history source isolation",e)}
 })
 as("manager",func(tx *sql.Tx){var count int
  if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.security_maintenance_audit").Scan(&count);e!=nil || count!=4{t.Fatal("audit count",e)}
  if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.security_maintenance_audit WHERE action='record_action' AND baseline_catalog_revision=2 AND baseline_receipt IS NOT NULL").Scan(&count);e!=nil || count!=1{t.Fatal("baseline audit",e)}
 })
 exec("UPDATE nexvanta.security_report SET evaluated_at=clock_timestamp()-interval '61 seconds' WHERE tenant_id=$1",tenant)
 read("report_stale","unavailable","evaluation_unavailable")
 var refreshed int
 if e=eval.QueryRowContext(ctx,"SELECT nexvanta.refresh_security_reviews()").Scan(&refreshed);e!=nil || refreshed!=1{t.Fatal("refresh",refreshed,e)}
 if e=eval.QueryRowContext(ctx,"SELECT nexvanta.refresh_security_reviews()").Scan(&refreshed);e!=nil || refreshed!=0{t.Fatal("duplicate refresh",refreshed,e)}
 exec("UPDATE nexvanta.security_work SET attempts=3 WHERE tenant_id=$1",tenant)
 read("evaluation_exhausted","unavailable","evaluation_unavailable")
 exec("UPDATE nexvanta.endpoint SET enabled=false WHERE tenant_id=$1 AND device_id=$2",tenant,id)
 read("device_disabled","unavailable","evaluation_unavailable")
 transition("technician","resume",4,nil,false)
 evaluate()
 t.Run("management_history_disabled",func(t *testing.T){testManagementHistoryPostgres(t,owner,u,tenant,id,cve,false)})
 exec("UPDATE nexvanta.tenant_principal SET tenant_id='00000000-0000-0000-0000-000000000081',enabled=false WHERE role_name='nx_test_manager'")
 exec("UPDATE nexvanta.tenant_principal SET tenant_id='00000000-0000-0000-0000-000000000082' WHERE role_name='nx_test_technician'")
 as("technician",func(tx *sql.Tx){var count int;if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_security_incidents($1,NULL,NULL)",id).Scan(&count);e!=nil || count!=0{t.Fatal("binding revocation",e)}})
 knowledge(2)
 as("technician",func(tx *sql.Tx){var count int
  if e:=tx.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.review_incident_knowledge($1,'security','synthetic',$2)",id,cve).Scan(&count);e!=nil || count!=0{t.Fatal("history tenant isolation",e)}
 })
 t.Log("V2_INCIDENT_KNOWLEDGE security_observations=2 first_evidence_immutable=true source_isolation=true tenant_isolation=true")
 t.Log("V2_SECURITY_MAINTENANCE tenant_scope=true audit=4 revision_fenced=true baseline=true fresh_inventory=true persists=true no_match_unverified=true catalog_change_review=true refresh=true exhausted=true disabled=true")
}
