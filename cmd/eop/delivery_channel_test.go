package main

import (
 "context"
 "bytes"
 "eop.local/s1lab/internal/channelhealth"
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

func TestDeliveryChannelRejectedProbeAndQueueReview(t *testing.T){
 n:=time.Now().UTC();s:=notifyStore(t,n);calls:=0
 receiver:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls++;if calls<=3{w.WriteHeader(503)}else if calls==4{w.WriteHeader(400)}else{w.WriteHeader(204)}}));defer receiver.Close()
 target:=receiver.URL+"/notifications";c,e:=notificationClient(target);if e!=nil{t.Fatal(e)}
 for _,offset:=range []time.Duration{0,5*time.Second,15*time.Second,15*time.Second+channelhealth.Cooldown}{
  if ok,e:=deliverOne(context.Background(),s,c,target,n.Add(offset));!ok||e!=nil{t.Fatal(ok,e)}
 }
 at:=n.Add(15*time.Second+channelhealth.Cooldown)
 if s.s.Notifications[0].Status!="failed"||s.s.DeliveryChannel.Status(at)!="circuit_open"||s.s.DeliveryChannel.Rejected!=1{t.Fatal(s.s.DeliveryChannel)}
 next:=clone(s.s);id:=uuid()
 if e=appendNotification(&next,Notification{ID:id+":opened",IncidentID:id,Severity:"warning",Status:"pending",CreatedAt:at,NextAttempt:at});e!=nil{t.Fatal(e)}
 if e=s.save(next);e!=nil{t.Fatal(e)}
 s,e=loadStore(s.dir);if e!=nil{t.Fatal(e)}
 r:=makeDeliveryChannelWithQueue(s.s.DeliveryChannel,s.s.Notifications,at)
 if r.QueueReady!=1||r.Pending!=1||r.Failed!=1||r.Observation!="recent"{t.Fatal(r)}
 if ok,e:=deliverOne(context.Background(),s,c,target,at.Add(channelhealth.Cooldown-time.Second));ok||e!=nil||calls!=4{t.Fatal(ok,e,calls)}
 if ok,e:=deliverOne(context.Background(),s,c,target,at.Add(channelhealth.Cooldown));!ok||e!=nil||calls!=5{t.Fatal(ok,e,calls)}
 r=makeDeliveryChannelWithQueue(s.s.DeliveryChannel,s.s.Notifications,at.Add(channelhealth.Cooldown))
 if r.Status!="last_receiver_accepted"||r.LastAccepted.IsZero(){t.Fatal(r)}
 var out bytes.Buffer
 if e=deliveryChannelTemplate.Execute(&out,r);e!=nil||!strings.Contains(out.String(),"Last acceptance"){t.Fatal(e)}
 raw,e:=json.Marshal(r);if e!=nil||strings.Contains(string(raw),"binding")||strings.Contains(string(raw),target){t.Fatal(e)}
}
