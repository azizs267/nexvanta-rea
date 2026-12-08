package channelhealth

import (
 "errors"
 "strconv"
 "strings"
 "time"
)

const Threshold=3
const Cooldown=time.Minute
const Freshness=5*time.Minute

type State struct{
 Target string `json:"target_fingerprint,omitempty"`
 Attempts uint64 `json:"attempts"`
 Accepted uint64 `json:"accepted"`
 Transient uint64 `json:"transient_failures"`
 Rejected uint64 `json:"receiver_rejections"`
 Local uint64 `json:"local_failures"`
 Streak int `json:"consecutive_transient_failures"`
 OpenUntil time.Time `json:"open_until"`
 LastAt time.Time `json:"last_attempt_at"`
 LastAccepted time.Time `json:"last_accepted_at"`
 LastClass string `json:"last_class,omitempty"`
}
func classify(label string)string{
 if label=="transport_error"{return "transient"}
 if label=="request_error"||label=="encode_error"{return "local"}
 if !strings.HasPrefix(label,"http_"){return ""}
 code,e:=strconv.Atoi(label[5:]);if e!=nil||code<100||code>599||strconv.Itoa(code)!=label[5:]{return ""}
 if code>=200&&code<300{return "accepted"}
 if code==408||code==429||code>=500{return "transient"}
 return "rejected"
}
func valid(s State,now time.Time)bool{
 if now.IsZero(){return false}
 if s.Target==""{return s==(State{})}
 if len(s.Target)!=64{return false};for _,c:=range s.Target{if !strings.ContainsRune("0123456789abcdef",c){return false}}
 if s.Accepted>s.Attempts||s.Transient>s.Attempts-s.Accepted||s.Rejected>s.Attempts-s.Accepted-s.Transient||s.Local!=s.Attempts-s.Accepted-s.Transient-s.Rejected||s.Streak<0||s.Streak>Threshold||uint64(s.Streak)>s.Transient{return false}
 if (s.Streak==Threshold)!=!s.OpenUntil.IsZero(){return false}
 if s.Attempts==0{return s.LastAt.IsZero()&&s.LastAccepted.IsZero()&&s.LastClass==""&&s.OpenUntil.IsZero()}
 if s.LastAt.IsZero()||s.LastAt.After(now)||(s.Accepted==0)!=s.LastAccepted.IsZero()||s.LastAccepted.After(s.LastAt){return false}
 if !s.OpenUntil.IsZero()&&!s.OpenUntil.Equal(s.LastAt.Add(Cooldown)){return false}
 switch s.LastClass{case "accepted":return s.Accepted>0&&s.LastAccepted.Equal(s.LastAt)&&s.Streak==0;case "rejected":return s.Rejected>0&&s.Streak==0;case "transient":return s.Transient>0&&s.Streak>0;case "local":return s.Local>0};return false
}
// A different explicitly configured receiver starts a new observation scope.
// No state is persisted until a real queued delivery attempt completes.
func Prepare(s State,target string,now time.Time)(State,bool,error){
 if !valid(s,now){return s,false,errors.New("invalid channel health")}
 if s.Target!=target{s=State{Target:target}}
 if target==""||!valid(s,now)||s.Attempts==^uint64(0){return s,false,errors.New("invalid channel scope or exhausted counter")}
 return s,s.OpenUntil.IsZero()||!now.Before(s.OpenUntil),nil
}
func Observe(s State,label string,now time.Time)(State,error){
 class:=classify(label)
 if s.Target==""||!valid(s,now)||s.Attempts==^uint64(0)||class==""||(!s.OpenUntil.IsZero()&&now.Before(s.OpenUntil)){return s,errors.New("invalid channel observation")}
 s.Attempts++;s.LastAt=now.UTC();s.LastClass=class
 switch class{
 case "accepted":s.Accepted++;s.LastAccepted=s.LastAt;s.Streak=0;s.OpenUntil=time.Time{}
 case "rejected":s.Rejected++;s.Streak=0;s.OpenUntil=time.Time{}
 case "transient":s.Transient++;if s.Streak<Threshold{s.Streak++}
 case "local":s.Local++
 }
 if s.Streak==Threshold{s.OpenUntil=s.LastAt.Add(Cooldown)}
 return s,nil
}
type Report struct{
 Status string `json:"status"`
 Circuit string `json:"circuit"`
 Health State `json:"health"`
}
func Review(s State,now time.Time)Report{
 r:=Report{Status:"invalid_evidence",Circuit:"unknown"}
 if !valid(s,now){return r}
 r.Health=s;r.Health.Target="" // never expose receiver fingerprint in report
 r.Circuit="closed"
 if !s.OpenUntil.IsZero(){r.Circuit="probe_eligible";if now.Before(s.OpenUntil){r.Circuit="cooldown"}}
 if s.Attempts==0{r.Status="no_observations";return r}
 if now.Sub(s.LastAt)>Freshness{r.Status="stale_observations";return r}
 switch s.LastClass{case "accepted":r.Status="recent_receiver_acceptance";case "transient":r.Status="transient_delivery_failure";case "rejected":r.Status="receiver_rejected";case "local":r.Status="local_delivery_failure"}
 return r
}
