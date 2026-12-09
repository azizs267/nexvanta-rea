package channelhealth

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)
func TestRecoveryRequiresAcceptance(t *testing.T){
 n:=time.Now().UTC();b:=strings.Repeat("a",64);s:=State{}
 for _,label:=range []string{"retryable_failure","local_error","retryable_failure","retryable_failure"}{var e error;s,e=s.Record(b,label,n);if e!=nil{t.Fatal(e)}}
 if s.Consecutive!=Threshold||s.Retryable!=3||s.Local!=1||s.Status(n)!="circuit_open"{t.Fatal(s)}
 at:=n.Add(Cooldown);s,e:=s.Record(b,"receiver_rejected",at);if e!=nil||s.Status(at)!="circuit_open"||s.Rejected!=1||s.Retryable!=3{t.Fatal(s,e)}
 if ok,e:=s.Allow(b,at.Add(Cooldown-time.Nanosecond));ok||e!=nil{t.Fatal(ok,e)}
 raw,e:=json.Marshal(s);if e!=nil{t.Fatal(e)};var restored State;if e=json.Unmarshal(raw,&restored);e!=nil{t.Fatal(e)}
 at=at.Add(Cooldown);s,e=restored.Record(b,"accepted",at);if e!=nil||s.Status(at)!="last_receiver_accepted"||s.Consecutive!=0||!s.LastAccepted.Equal(at){t.Fatal(s,e)}
 if s.Observation(at.Add(Freshness))!="recent"||s.Observation(at.Add(Freshness+time.Nanosecond))!="stale"{t.Fatal("freshness boundary")}
}
func TestLegacyAndCorruptChannel(t *testing.T){
 n:=time.Now().UTC();b:=strings.Repeat("a",64);s:=State{Binding:b,LastAt:n,LastOutcome:"accepted",Accepted:1}
 if s.Status(n)!="last_receiver_accepted"||!s.LastAccepted.IsZero(){t.Fatal(s)}
 s.Consecutive=3;s.OpenUntil=n.Add(Cooldown);s.LastOutcome="retryable_failure";s.Retryable=1
 if s.Status(n)!="invalid_state"||s.Observation(n)!="unavailable"{t.Fatal(s)}
 if ok,e:=s.Allow(strings.Repeat("b",64),n);ok||e==nil{t.Fatal("invalid state bypassed by change",ok,e)}
}
