package main

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)
func TestDeliveryChannelCooldownPersistence(t *testing.T){
 n:=time.Now().UTC();s:=notifyStore(t,n);id:=s.s.Notifications[0].ID;calls:=0
 receiver:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  calls++;if r.Header.Get("Idempotency-Key")!=id{t.Error("identity changed")}
  if calls<=3{w.WriteHeader(503)}else{w.WriteHeader(204)}
 }));defer receiver.Close()
 target:=receiver.URL+"/notifications";c,e:=notificationClient(target);if e!=nil{t.Fatal(e)}
 for _,offset:=range []time.Duration{0,5*time.Second,15*time.Second}{
  if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(offset));!ok||e!=nil{t.Fatal(ok,e)}
 }
 if s.s.Notifications[0].Attempts!=3||s.s.DeliveryChannel.Streak!=3||calls!=3{t.Fatal(s.s.DeliveryChannel)}
 s,e=loadStore(s.dir);if e!=nil{t.Fatal(e)}
 if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(74*time.Second));ok||e!=nil||calls!=3||s.s.Notifications[0].Attempts!=3{t.Fatal(ok,e,calls)}
 if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(75*time.Second));!ok||e!=nil{t.Fatal(ok,e)}
 s,e=loadStore(s.dir);if e!=nil{t.Fatal(e)}
 r:=makeDeliveryChannelReport(s.s,n.Add(75*time.Second))
 if calls!=4||s.s.Notifications[0].Status!="delivered"||r.Circuit!="closed"||r.Health.Accepted!=1||r.Health.Attempts!=4||r.Pending!=0{t.Fatal(r)}
 var out bytes.Buffer;if e=deliveryChannelTemplate.Execute(&out,r);e!=nil||!strings.Contains(out.String(),"Delivery channel health"){t.Fatal(e)}
}
func TestDeliveryChannelAdminRoutes(t *testing.T){
 dir,_,s,c,_:=lab(t);pw,e:=read(dir,"admin-password");if e!=nil{t.Fatal(e)}
 for _,path:=range []string{"/lab/delivery-channel-health","/lab/delivery-channel-health-report"}{
  res,e:=c.Get(s.URL+path);if e!=nil{t.Fatal(e)};res.Body.Close();if res.StatusCode!=401{t.Fatal(res.StatusCode)}
  req,_:=http.NewRequest("GET",s.URL+path,nil);req.SetBasicAuth("lab-admin",string(pw));res,e=c.Do(req);if e!=nil{t.Fatal(e)}
  if res.StatusCode!=200||res.Header.Get("Cache-Control")!="no-store"{res.Body.Close();t.Fatal(res.StatusCode)}
  if path=="/lab/delivery-channel-health"{var r DeliveryChannelReport;if json.NewDecoder(res.Body).Decode(&r)!=nil||r.Status!="no_observations"||r.Health.Target!=""{res.Body.Close();t.Fatal(r)}}
  res.Body.Close()
 }
}
