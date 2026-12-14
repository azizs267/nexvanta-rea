package main

import (
 "encoding/json"
 "io"
 "net/http"
 "strings"
 "testing"
 "time"
)

func TestNotificationOperationsHTTP(t *testing.T) {
 dir,a,server,c,_:=lab(t)
 n:=time.Now().UTC()
 item:=payloadCapacityNotice("00000000-0000-4000-8000-000000000002","opened",n)
 item.Status="failed";item.LastResult="private-result";item.NextAttempt=time.Time{};item.Attempts=1
 a.s.mu.Lock()
 next:=clone(a.s.s);next.Notifications=[]Notification{item}
 err:=a.s.save(next);a.s.mu.Unlock()
 if err!=nil{t.Fatal(err)}
 pw,err:=read(dir,"admin-password");if err!=nil{t.Fatal(err)}
 for _,path:=range []string{"/lab/notification-operations","/lab/notification-operations-report"}{
  resp,err:=c.Get(server.URL+path);if err!=nil{t.Fatal(err)}
  resp.Body.Close();if resp.StatusCode!=401{t.Fatal(resp.StatusCode)}
  req,_:=http.NewRequest("GET",server.URL+path,nil);req.SetBasicAuth("lab-admin",string(pw))
  resp,err=c.Do(req);if err!=nil{t.Fatal(err)}
  body,err:=io.ReadAll(resp.Body);resp.Body.Close()
  if err!=nil||resp.StatusCode!=200||resp.Header.Get("Cache-Control")!="no-store"||strings.Contains(string(body),"private-result"){t.Fatal(resp.StatusCode,err,string(body))}
  if strings.HasSuffix(path,"-report"){
   if !strings.Contains(string(body),"Notification operations")||!strings.Contains(string(body),"attention_required"){t.Fatal(string(body))}
  }else{
   var r NotificationOperationsReport
   if json.Unmarshal(body,&r)!=nil||r.Failed!=1||r.Status!="attention_required"||len(r.Rows)!=1||r.Rows[0].ResultClass!="unknown_result"{t.Fatal(string(body))}
  }
 }
}
