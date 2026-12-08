package channelhealth

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)
func TestCircuitAndRestart(t *testing.T){
 n:=time.Now().UTC();target:=strings.Repeat("a",64);s,ok,e:=Prepare(State{},target,n);if !ok||e!=nil{t.Fatal(e)}
 for _,label:=range []string{"transport_error","http_503","http_429"}{s,e=Observe(s,label,n);if e!=nil{t.Fatal(e)}}
 raw,e:=json.Marshal(s);if e!=nil{t.Fatal(e)};var restored State;if e=json.Unmarshal(raw,&restored);e!=nil{t.Fatal(e)}
 if _,ok,e=Prepare(restored,target,n.Add(59*time.Second));ok||e!=nil{t.Fatal(ok,e)}
 if _,e=Observe(restored,"http_204",n.Add(59*time.Second));e==nil{t.Fatal("early probe")}
 later:=n.Add(Cooldown);s,ok,e=Prepare(restored,target,later);if !ok||e!=nil{t.Fatal(ok,e)}
 s,e=Observe(s,"http_503",later);if e!=nil||!s.OpenUntil.Equal(later.Add(Cooldown)){t.Fatal(s,e)}
 s,e=Observe(s,"http_204",later.Add(Cooldown));if e!=nil||s.Streak!=0||!s.OpenUntil.IsZero()||s.Accepted!=1||s.Attempts!=5{t.Fatal(s,e)}
 r:=Review(s,later.Add(Cooldown));if r.Status!="recent_receiver_acceptance"||r.Health.Target!=""{t.Fatal(r)}
 if r=Review(s,later.Add(Cooldown+Freshness+time.Second));r.Status!="stale_observations"{t.Fatal(r)}
}
func TestScopeAndFailureClasses(t *testing.T){
 n:=time.Now().UTC();target:=strings.Repeat("a",64);s,_,_:=Prepare(State{},target,n)
 s,e:=Observe(s,"http_503",n);if e!=nil{t.Fatal(e)}
 s,e=Observe(s,"encode_error",n);if e!=nil||s.Streak!=1||s.Local!=1{t.Fatal(s,e)}
 s,e=Observe(s,"http_400",n);if e!=nil||s.Streak!=0||s.Rejected!=1{t.Fatal(s,e)}
 if r:=Review(s,n);r.Status!="receiver_rejected"{t.Fatal(r)}
 if _,e=Observe(s,"raw body",n);e==nil{t.Fatal("invalid result")}
 if _,_,e=Prepare(s,target,n.Add(-time.Second));e==nil{t.Fatal("time regression")}
 fresh,ok,e:=Prepare(s,strings.Repeat("b",64),n);if e!=nil||!ok||fresh.Attempts!=0||s.Attempts!=3{t.Fatal(fresh,ok,e)}
 if r:=Review(fresh,n);r.Status!="no_observations"{t.Fatal(r)}
}
