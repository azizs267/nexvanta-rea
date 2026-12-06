package main

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "log"
 "net/http"
 "os"
 "os/signal"
 "regexp"
 "syscall"
 "time"

 "eop.local/s1lab/internal/telemetry"
)

type securityNotice struct {
 ID string `json:"delivery_id"`
 Tenant string `json:"tenant_id"`
 Device string `json:"device_id"`
 Class string `json:"source_class"`
 CVE string `json:"cve_id"`
 Sequence int `json:"sequence"`
}
type securityDelivery struct{ Notice securityNotice; Token string; Attempt int }
var v2NoticeCVERE=regexp.MustCompile(`^CVE-[0-9]{4}-[0-9]{4,}$`)
func claimSecurityDelivery(ctx context.Context,db *sql.DB)(securityDelivery,bool,error){
 var j securityDelivery;n:=&j.Notice
 e:=db.QueryRowContext(ctx,"SELECT delivery_id::text,lease_token::text,attempt,tenant_id::text,device_id::text,source_class,cve,sequence FROM nexvanta.claim_security_delivery()").Scan(&n.ID,&j.Token,&j.Attempt,&n.Tenant,&n.Device,&n.Class,&n.CVE,&n.Sequence)
 if e==sql.ErrNoRows{return j,false,nil}
 if e!=nil{return j,false,errors.New("notification claim unavailable")}
 return j,true,nil
}
func finishSecurityDelivery(ctx context.Context,db *sql.DB,j securityDelivery,accepted bool)(bool,error){
 var ok bool
 e:=db.QueryRowContext(ctx,"SELECT nexvanta.finish_security_delivery($1::uuid,$2::uuid,$3)",j.Notice.ID,j.Token,accepted).Scan(&ok)
 if e!=nil{return false,errors.New("notification finish unavailable")}
 return ok,nil
}
func sendSecurityNotice(ctx context.Context,c *http.Client,token string,n securityNotice)bool{
 if !notificationTokenRE.MatchString(token) || !uuidRE.MatchString(n.ID) || !uuidRE.MatchString(n.Tenant) || !uuidRE.MatchString(n.Device) ||
 (n.Class!="native" && n.Class!="synthetic") || n.Sequence<0 || n.Sequence>2{return false}
 if !v2NoticeCVERE.MatchString(n.CVE) || len(n.CVE)>32{return false}
 b,e:=json.Marshal(n);if e!=nil{return false}
 req,e:=http.NewRequestWithContext(ctx,"POST","http://127.0.0.1:8447/lab/security-notice",bytes.NewReader(b));if e!=nil{return false}
 req.Header.Set("Content-Type","application/json")
 req.Header.Set("Authorization","Bearer "+token)
 req.Header.Set("Idempotency-Key",n.ID)
 resp,e:=c.Do(req);if e!=nil{return false};defer resp.Body.Close()
 if resp.StatusCode!=200 && resp.StatusCode!=201{return false}
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,1025));if e!=nil || len(raw)>1024 || !telemetry.ValidPayloadObject(raw){return false}
 var fields map[string]json.RawMessage
 if json.Unmarshal(raw,&fields)!=nil || len(fields)!=2{return false}
 var id,status string
 return json.Unmarshal(fields["delivery_id"],&id)==nil && json.Unmarshal(fields["status"],&status)==nil && id==n.ID && status=="accepted"
}
func deliverSecurity(ctx context.Context,db *sql.DB,c *http.Client,token string)(bool,error){
 j,ok,e:=claimSecurityDelivery(ctx,db);if e!=nil || !ok{return false,e}
 accepted:=sendSecurityNotice(ctx,c,token,j.Notice)
 // Commit the actual receiver acknowledgement, or retain for bounded retry.
 return finishSecurityDelivery(ctx,db,j,accepted)
}
func securityNotifierV2Lab(mode string)error{
 if mode!="once" && mode!="loop"{return errors.New("v2-security-notify once|loop")}
 token:=os.Getenv("NEXVANTA_LAB_NOTICE_TOKEN")
 if !notificationTokenRE.MatchString(token){return errors.New("separate 64 hex lab notice token required")}
 db,e:=openV2DiagnosticDB();if e!=nil{return e};defer db.Close()
 ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer stop()
 startup,cancel:=context.WithTimeout(ctx,5*time.Second);e=notifierDBAllowed(startup,db);cancel();if e!=nil{return e}
 client:=v2WarningNotificationClient();defer client.CloseIdleConnections()
 var next time.Time
 for{
  if ctx.Err()!=nil{return nil}
  if !time.Now().Before(next){
   c,done:=context.WithTimeout(ctx,5*time.Second);var count int
   e=db.QueryRowContext(c,"SELECT nexvanta.queue_security_reminders()").Scan(&count);done()
   next=time.Now().Add(10*time.Second)
   if e!=nil{if mode=="once"{return errors.New("reminder scan unavailable")};log.Print("event=security_reminder_scan_unavailable")}
  }
  c,done:=context.WithTimeout(ctx,10*time.Second);ok,e:=deliverSecurity(c,db,client,token);done()
  if mode=="once"{if e!=nil{return e};log.Print("event=security_notification_attempt_cycle_complete");return nil}
  if e!=nil{log.Print("event=security_notification_attempt_unavailable recovery=lease")}
  if ok{continue}
  select{case <-ctx.Done():return nil;case <-time.After(time.Second):}
 }
}
