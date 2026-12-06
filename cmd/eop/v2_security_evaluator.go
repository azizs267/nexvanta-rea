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

type securityLease struct{
 Tenant,Device,Class string
 Generation int64
 Revision int
 Token string
}
type v2SecurityResult struct{
 Tenant string `json:"tenant_id"`
 Device string `json:"device_id"`
 Class string `json:"source_class"`
 Revision int `json:"catalog_revision"`
 SHA string `json:"bundle_sha256"`
 Receipt *string `json:"inventory_receipt"`
 AsOf time.Time `json:"as_of"`
 Status string `json:"status"`
 Priorities []SecurityPriority `json:"priorities"`
}
func claimSecurityReview(ctx context.Context,db *sql.DB)(securityLease,bool,error){
 var j securityLease
 e:=db.QueryRowContext(ctx,"SELECT tenant_id::text,device_id::text,source_class,generation,catalog_revision,lease_token::text FROM nexvanta.claim_security_review()").Scan(&j.Tenant,&j.Device,&j.Class,&j.Generation,&j.Revision,&j.Token)
 if e==sql.ErrNoRows{return j,false,nil}
 if e!=nil{return j,false,errors.New("security claim unavailable")}
 return j,true,nil
}
func securityResult(j securityLease,r V2StoredAdvisoryReview)v2SecurityResult{
 out:=v2SecurityResult{Tenant:j.Tenant,Device:j.Device,Class:j.Class,Revision:r.Revision,SHA:r.Review.BundleSHA256,AsOf:r.Review.Match.AsOf,Status:r.Review.Match.Status,Priorities:[]SecurityPriority{}}
 if r.Review.Inventory!=nil{v:=r.Review.Inventory.ReceiptID;out.Receipt=&v}
 out.Priorities=append(out.Priorities,r.Review.Priorities...)
 return out
}
func finishSecurityReview(ctx context.Context,db *sql.DB,j securityLease,r v2SecurityResult)(bool,error){
 b,e:=json.Marshal(r);if e!=nil || len(b)>131072{return false,errors.New("security report exceeds bound")}
 var ok bool
 e=db.QueryRowContext(ctx,"SELECT nexvanta.finish_security_review($1::uuid,$2::uuid,$3::text,$4::bigint,$5::int,$6::uuid,$7::jsonb)",j.Tenant,j.Device,j.Class,j.Generation,j.Revision,j.Token,string(b)).Scan(&ok)
 if e!=nil{return false,errors.New("security finish unavailable")}
 return ok,nil
}
func evaluateSecurityReview(ctx context.Context,db *sql.DB)(bool,error){
 j,ok,e:=claimSecurityReview(ctx,db);if e!=nil || !ok{return false,e}
 r,e:=readStoredV2Advisories(ctx,db,j.Tenant,j.Device,j.Class);if e!=nil{return false,e}
 return finishSecurityReview(ctx,db,j,securityResult(j,r))
}
func securityEvaluatorLab(mode string)error{
 if mode!="once" && mode!="loop"{return errors.New("v2-security-evaluate once|loop")}
 db,e:=openV2DiagnosticDB();if e!=nil{return e};defer db.Close()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 startup,cancel:=context.WithTimeout(ctx,5*time.Second);e=evaluatorDBAllowed(startup,db);cancel();if e!=nil{return e}
 var nextRefresh time.Time
 for{
  if ctx.Err()!=nil{return nil}
  if !time.Now().Before(nextRefresh){
   c,done:=context.WithTimeout(ctx,5*time.Second);var count int
   e=db.QueryRowContext(c,"SELECT nexvanta.refresh_security_reviews()").Scan(&count);done()
   nextRefresh=time.Now().Add(10*time.Second)
   if e!=nil{if mode=="once"{return errors.New("security refresh unavailable")};log.Print("event=security_refresh_unavailable")}
  }
  c,done:=context.WithTimeout(ctx,10*time.Second);ok,e:=evaluateSecurityReview(c,db);done()
  if mode=="once"{if e!=nil{return e};if ok{log.Print("event=security_review_persisted")}else{log.Print("event=no_security_review_published")};return nil}
  if e!=nil{log.Print("event=security_review_unavailable recovery=lease")}
  if ok{continue}
  select{case <-ctx.Done():return nil;case <-time.After(time.Second):}
 }
}
