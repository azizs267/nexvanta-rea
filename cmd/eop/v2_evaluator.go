package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "log"
 "os"
 "os/signal"
 "syscall"
 "time"
)

type diagnosticLease struct{
 Tenant,Device,Class string
 Generation int64
 Token string
}
func evaluatorDBAllowed(ctx context.Context,db *sql.DB)error{
 if e:=diagnosticDBAllowed(ctx,db);e!=nil{return e}
 var allowed bool
 if e:=db.QueryRowContext(ctx,"SELECT pg_has_role(session_user,'nexvanta_evaluator','MEMBER')").Scan(&allowed);e!=nil || !allowed{return errors.New("dedicated evaluator login required")}
 return nil
}
func claimDiagnostic(ctx context.Context,db *sql.DB)(diagnosticLease,bool,error){
 var j diagnosticLease
 e:=db.QueryRowContext(ctx,"SELECT tenant_id::text,device_id::text,source_class,generation,lease_token::text FROM nexvanta.claim_diagnostic()").Scan(&j.Tenant,&j.Device,&j.Class,&j.Generation,&j.Token)
 if e==sql.ErrNoRows{return j,false,nil}
 if e!=nil{return j,false,errors.New("diagnostic claim unavailable")}
 return j,true,nil
}
func finishDiagnostic(ctx context.Context,db *sql.DB,j diagnosticLease,r V2DiagnosticReport)(bool,error){
 b,e:=json.Marshal(r);if e!=nil || len(b)>262144{return false,errors.New("diagnostic report exceeds bound")}
 var ok bool
 e=db.QueryRowContext(ctx,"SELECT nexvanta.finish_diagnostic($1::uuid,$2::uuid,$3::text,$4::bigint,$5::uuid,$6::jsonb)",j.Tenant,j.Device,j.Class,j.Generation,j.Token,string(b)).Scan(&ok)
 if e!=nil{return false,errors.New("diagnostic finish unavailable")}
 return ok,nil
}
func evaluateDiagnostic(ctx context.Context,db *sql.DB)(bool,error){
 j,ok,e:=claimDiagnostic(ctx,db);if e!=nil || !ok{return false,e}
 r,e:=readV2Diagnostics(ctx,db,j.Tenant,j.Device,j.Class)
 if e!=nil{return false,e}
 return finishDiagnostic(ctx,db,j,r)
}
// Opt-in separate local backend process, not an endpoint agent. One bounded
// evaluation at a time. A failed attempt retains lease for expiry/recovery.
func evaluatorV2Lab(mode string)error{
 if mode!="once" && mode!="loop"{return errors.New("v2-evaluate once|loop")}
 db,e:=openV2DiagnosticDB();if e!=nil{return e};defer db.Close()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 startup,cancel:=context.WithTimeout(ctx,5*time.Second)
 e=evaluatorDBAllowed(startup,db);cancel();if e!=nil{return e}
 var nextRefresh time.Time
 for{
  if ctx.Err()!=nil{return nil}
  if !time.Now().Before(nextRefresh){
   c,done:=context.WithTimeout(ctx,5*time.Second)
   var count int
   e:=db.QueryRowContext(c,"SELECT nexvanta.refresh_diagnostics()").Scan(&count);done()
   nextRefresh=time.Now().Add(10*time.Second)
   if e!=nil{if mode=="once"{return errors.New("diagnostic refresh unavailable")};log.Print("event=diagnostic_refresh_unavailable")}
  }
  c,done:=context.WithTimeout(ctx,10*time.Second);ok,e:=evaluateDiagnostic(c,db);done()
  if mode=="once"{
   if e!=nil{return e}
   if ok{log.Print("event=diagnostic_persisted")}else{log.Print("event=no_diagnostic_published")}
   return nil
  }
  if e!=nil{log.Print("event=diagnostic_evaluation_unavailable recovery=lease")}
  if ok{continue}
  select{case <-ctx.Done():return nil;case <-time.After(time.Second):}
 }
}
