package channelhealth

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)
func TestCircuitPersistenceAndRecovery(t *testing.T){
 n:=time.Now().UTC();b:=strings.Repeat("a",64);s:=State{}
 for i:=0;i<Threshold;i++{var e error;s,e=s.Record(b,"retryable_failure",n);if e!=nil{t.Fatal(e)}}
 if s.Status(n)!="circuit_open"||s.Retryable!=3{t.Fatal(s)}
 if ok,e:=s.Allow(b,n.Add(Cooldown-time.Nanosecond));ok||e!=nil{t.Fatal(ok,e)}
 raw,e:=json.Marshal(s);if e!=nil{t.Fatal(e)};var restored State;if e=json.Unmarshal(raw,&restored);e!=nil{t.Fatal(e)}
 now:=n.Add(Cooldown);if restored.Status(now)!="probe_eligible"{t.Fatal(restored)}
 s,e=restored.Record(b,"retryable_failure",now);if e!=nil||s.Status(now)!="circuit_open"{t.Fatal(s,e)}
 now=now.Add(Cooldown);s,e=s.Record(b,"accepted",now);if e!=nil||s.Status(now)!="last_receiver_accepted"||s.Consecutive!=0||s.Accepted!=1||s.Retryable!=4{t.Fatal(s,e)}
}
func TestRejectionLocalErrorAndReceiverChange(t *testing.T){
 n:=time.Now().UTC();b:=strings.Repeat("a",64);c:=strings.Repeat("b",64);s:=State{}
 s,e:=s.Record(b,"retryable_failure",n);if e!=nil{t.Fatal(e)}
 s,e=s.Record(b,"receiver_rejected",n);if e!=nil||s.Consecutive!=0||s.Status(n)!="receiver_rejected"{t.Fatal(s,e)}
 for i:=0;i<3;i++{s,e=s.Record(b,"retryable_failure",n);if e!=nil{t.Fatal(e)}}
 s,e=s.Record(b,"local_error",n.Add(Cooldown));if e!=nil||s.Status(n.Add(Cooldown))!="circuit_open"{t.Fatal(s,e)}
 s,e=s.Record(c,"accepted",n.Add(Cooldown));if e!=nil||s.Binding!=c||s.Accepted!=1||s.Retryable!=0||s.Local!=0{t.Fatal(s,e)}
 if _,e=s.Allow(c,n);e==nil{t.Fatal("clock regression accepted")}
 s.Consecutive=3;if s.Status(n.Add(Cooldown))!="invalid_state"{t.Fatal(s)}
}
