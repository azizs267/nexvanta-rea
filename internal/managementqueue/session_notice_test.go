package managementqueue

import (
 "context"
 "database/sql"
 "testing"
 "time"
)
func TestSessionNoticeRetryFencing(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 if r:=b.PollSessionAlerts();r.QueueBlocked||len(r.Transitions)!=1{t.Fatal(r)}
 b.PollSessionAlerts()
 if _,s:=b.SessionNoticeQueue();s.Pending!=1{t.Fatal(s)}
 first,ok:=b.ClaimSessionNotice();if !ok||first.Attempts!=1{t.Fatal(first)}
 if _,ok=b.ClaimSessionNotice();ok{t.Fatal("duplicate lease")}
 now=now.Add(sessionNoticeLease)
 if b.FinishSessionNotice(first.ID,first.Attempts,true){t.Fatal("expired finish")}
 if _,ok=b.ClaimSessionNotice();ok{t.Fatal("retry too early")}
 now=now.Add(5*time.Second)
 second,ok:=b.ClaimSessionNotice();if !ok||second.ID!=first.ID||second.Attempts!=2{t.Fatal(second)}
 if b.FinishSessionNotice(first.ID,first.Attempts,true){t.Fatal("stale finish")}
 if !b.FinishSessionNotice(second.ID,second.Attempts,false){t.Fatal("finish")}
 now=now.Add(30*time.Second)
 third,ok:=b.ClaimSessionNotice();if !ok||third.ID!=first.ID||third.Attempts!=3{t.Fatal(third)}
 if !b.FinishSessionNotice(third.ID,third.Attempts,false){t.Fatal("finish")}
 if _,s:=b.SessionNoticeQueue();s.Dead!=1||s.Pending!=0{t.Fatal(s)}
 if !b.DiscardDeadSessionNotice(first.ID)||b.DiscardDeadSessionNotice(first.ID){t.Fatal("discard")}
}
func TestSessionNoticeCapacityAtomic(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.audit.mu.Lock()
 for i:=0;i<sessionNoticeLimit;i++{if !b.audit.enqueueNotices([]SessionAlertTransition{{Kind:"opened"}},now){t.Fatal("enqueue")}}
 b.audit.mu.Unlock()
 b.observe(auditVerificationFailure)
 if r:=b.PollSessionAlerts();!r.QueueBlocked||len(r.Transitions)!=0||len(r.Open)!=0{t.Fatal(r)}
 n,ok:=b.ClaimSessionNotice();if !ok||!b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 if r:=b.PollSessionAlerts();r.QueueBlocked||len(r.Open)!=1||len(r.Transitions)!=1{t.Fatal(r)}
 if _,s:=b.SessionNoticeQueue();s.Pending!=sessionNoticeLimit{t.Fatal(s)}
 if b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal("duplicate completion")}
}
func TestSessionNoticeClockRollbackAndFIFO(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 for i:=0;i<3;i++{b.observe(auditProviderFailure)}
 b.PollSessionAlerts()
 n,ok:=b.ClaimSessionNotice();if !ok{t.Fatal(n)}
 if !b.FinishSessionNotice(n.ID,n.Attempts,false){t.Fatal(n)}
 if _,ok=b.ClaimSessionNotice();ok{t.Fatal("overtook retry")}
 now=now.Add(-time.Second)
 if _,ok=b.ClaimSessionNotice();ok{t.Fatal("rollback claim")}
 now=now.Add(auditWindow+time.Second)
 retry,ok:=b.ClaimSessionNotice();if !ok||retry.ID!=n.ID||retry.Attempts!=2{t.Fatal(retry)}
 if !b.FinishSessionNotice(retry.ID,retry.Attempts,true){t.Fatal(retry)}
 next,ok:=b.ClaimSessionNotice();if !ok||next.ID<=retry.ID{t.Fatal(next)}
}
