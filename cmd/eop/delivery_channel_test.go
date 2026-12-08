package main

import (
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)
func TestDeliveryChannelHoldAndRestart(t *testing.T){
 n:=time.Now().UTC();s:=notifyStore(t,n);calls:=0
 receiver:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls++;if calls<=3{w.WriteHeader(503)}else{w.WriteHeader(204)}}));defer receiver.Close()
 target:=receiver.URL+"/notifications";c,e:=notificationClient(target);if e!=nil{t.Fatal(e)}
 for _,at:=range []time.Time{n,n.Add(5*time.Second),n.Add(15*time.Second)}{if ok,e:=deliverOne(context.Background(),s,c,target,at);!ok||e!=nil{t.Fatal(ok,e)}}
 if s.s.DeliveryChannel.Status(n.Add(15*time.Second))!="circuit_open"||s.s.Notifications[0].Attempts!=3{t.Fatal(s.s.DeliveryChannel)}
 s,e=loadStore(s.dir);if e!=nil{t.Fatal(e)}
 if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(35*time.Second));ok||e!=nil||calls!=3||s.s.Notifications[0].Attempts!=3{t.Fatal(ok,e,calls)}
 if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(45*time.Second));!ok||e!=nil{t.Fatal(ok,e)}
 if s.s.Notifications[0].Status!="delivered"||s.s.DeliveryChannel.Status(n.Add(45*time.Second))!="last_receiver_accepted"||calls!=4{t.Fatal(s.s.DeliveryChannel,calls)}
}
func TestDeliveryChannelAuthorizedReport(t *testing.T){
 dir,_,s,c,_:=lab(t);pw,e:=read(dir,"admin-password");if e!=nil{t.Fatal(e)}
 for _,p:=range []string{"/lab/delivery-channel","/lab/delivery-channel-report"}{
  res,e:=c.Get(s.URL+p);if e!=nil{t.Fatal(e)};res.Body.Close();if res.StatusCode!=401{t.Fatal(res.StatusCode)}
  req,_:=http.NewRequest("GET",s.URL+p,nil);req.SetBasicAuth("lab-admin",string(pw));res,e=c.Do(req);if e!=nil{t.Fatal(e)}
  if res.StatusCode!=200{res.Body.Close();t.Fatal(res.StatusCode)}
  if !strings.HasSuffix(p,"-report"){var r DeliveryChannelReport;if json.NewDecoder(res.Body).Decode(&r)!=nil||r.Status!="no_observations"{res.Body.Close();t.Fatal(r)}}
  res.Body.Close()
 }
}
