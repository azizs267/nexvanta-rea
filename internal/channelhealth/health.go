package channelhealth

import (
 "errors"
 "encoding/hex"
 "time"
)

const Threshold=3
const Cooldown=30*time.Second

// One persisted observation channel per configured receiver fingerprint.
// Counters are committed outcomes, not network requests or uptime.
type State struct {
 Binding string `json:"binding,omitempty"`
 LastAt time.Time `json:"last_at"`
 LastOutcome string `json:"last_outcome,omitempty"`
 OpenUntil time.Time `json:"open_until"`
 Consecutive int `json:"consecutive_retryable_failures"`
 Accepted uint64 `json:"accepted"`
 Retryable uint64 `json:"retryable_failures"`
 Rejected uint64 `json:"receiver_rejections"`
 Local uint64 `json:"local_errors"`
}
func bindingOK(s string)bool{b,e:=hex.DecodeString(s);return e==nil&&len(b)==32&&hex.EncodeToString(b)==s}
func outcomeOK(s string)bool{return s=="accepted"||s=="retryable_failure"||s=="receiver_rejected"||s=="local_error"}
func (s State) valid(now time.Time)bool{
 if now.IsZero(){return false}
 if s.Binding==""{return s==(State{})}
 if !bindingOK(s.Binding)||s.LastAt.IsZero()||s.LastAt.After(now)||!outcomeOK(s.LastOutcome)||s.Consecutive<0||s.Consecutive>Threshold{return false}
 if s.OpenUntil.IsZero(){if s.Consecutive==Threshold{return false}}else if s.Consecutive!=Threshold||!s.OpenUntil.Equal(s.LastAt.Add(Cooldown)){return false}
 switch s.LastOutcome{case "accepted":return s.Accepted>0&&s.Consecutive==0;case "receiver_rejected":return s.Rejected>0&&s.Consecutive==0;case "retryable_failure":return s.Retryable>0&&s.Consecutive>0;case "local_error":return s.Local>0&&(s.Consecutive==0||s.Consecutive==Threshold)}
 return false
}
// The caller serializes actual sends. A changed receiver starts a new
// observation epoch only when a result is committed, never on a read.
func (s State) Allow(binding string,now time.Time)(bool,error){
 if !bindingOK(binding)||!s.valid(now){return false,errors.New("invalid channel state")}
 return s.Binding!=binding||s.OpenUntil.IsZero()||!now.Before(s.OpenUntil),nil
}
func(s State) Record(binding,outcome string,now time.Time)(State,error){
 allowed,e:=s.Allow(binding,now);if e!=nil||!allowed||!outcomeOK(outcome){return s,errors.New("channel outcome rejected")}
 if s.Binding!=binding{s=State{Binding:binding}}
 old:=s;wasOpen:=!s.OpenUntil.IsZero()
 inc:=func(v *uint64)bool{if *v==^uint64(0){return false};*v++;return true}
 switch outcome{
 case "accepted":if !inc(&s.Accepted){return old,errors.New("channel counter exhausted")};s.Consecutive=0;s.OpenUntil=time.Time{}
 case "receiver_rejected":if !inc(&s.Rejected){return old,errors.New("channel counter exhausted")};s.Consecutive=0;s.OpenUntil=time.Time{}
 case "retryable_failure":if !inc(&s.Retryable){return old,errors.New("channel counter exhausted")};if s.Consecutive<Threshold{s.Consecutive++};if s.Consecutive==Threshold{s.OpenUntil=now.Add(Cooldown).UTC()}
 case "local_error":if !inc(&s.Local){return old,errors.New("channel counter exhausted")};if wasOpen{s.OpenUntil=now.Add(Cooldown).UTC()}else{s.Consecutive=0}
 }
 s.LastAt=now.UTC();s.LastOutcome=outcome
 return s,nil
}
func(s State) Status(now time.Time)string{
 if !s.valid(now){return "invalid_state"};if s.Binding==""{return "no_observations"}
 if !s.OpenUntil.IsZero(){if now.Before(s.OpenUntil){return "circuit_open"};return "probe_eligible"}
 switch s.LastOutcome{case "accepted":return "last_receiver_accepted";case "retryable_failure":return "degraded";case "receiver_rejected":return "receiver_rejected";default:return "local_error"}
}
