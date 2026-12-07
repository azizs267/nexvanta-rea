package managementqueue

import (
 "context"
 "database/sql"
 "testing"
 "time"
)
func TestSessionAcknowledgmentAndReminders(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 r:=b.PollSessionAlerts()
 x:=r.Open[0]
 if x.Revision==0{t.Fatal(x)}
 now=now.Add(sessionFirstReminder)
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if got:=b.EnqueueSessionReminders();got.Enqueued!=0{t.Fatal("before acceptance",got)}
 n,ok:=b.ClaimSessionNotice();if !ok||!b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 now=now.Add(sessionFirstReminder-time.Second)
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if got:=b.EnqueueSessionReminders();got.Enqueued!=0{t.Fatal("early",got)}
 now=now.Add(time.Second)
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if got:=b.EnqueueSessionReminders();got.Enqueued!=1{t.Fatal(got)}
 if got:=b.EnqueueSessionReminders();got.Enqueued!=0{t.Fatal("duplicate",got)}
 n,ok=b.ClaimSessionNotice();if !ok||n.Transition.Kind!="reminder"||n.Transition.Alert.Revision!=x.Revision{t.Fatal(n)}
 if !b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 now=now.Add(sessionNextReminder)
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if got:=b.EnqueueSessionReminders();got.Enqueued!=1{t.Fatal(got)}
 if !b.AcknowledgeSessionAlert(x.Code,x.Revision)||!b.AcknowledgeSessionAlert(x.Code,x.Revision){t.Fatal("ack")}
 if _,s:=b.SessionNoticeQueue();s.Pending!=0{t.Fatal("pending reminder not suppressed",s)}
 r=b.PollSessionAlerts()
 if r.Open[0].AcknowledgedAt.IsZero()||r.Open[0].Reminders!=2{t.Fatal(r)}
 now=now.Add(sessionNextReminder)
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if got:=b.EnqueueSessionReminders();got.Enqueued!=0{t.Fatal("acked reminder",got)}
}
func TestSessionAcknowledgmentRevisionFencing(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 for i:=0;i<3;i++{now=now.Add(auditWindow);b.observe(auditAdmitted);for j:=0;j<i;j++{b.observe(auditPressure)}}
 now=now.Add(auditWindow)
 old:=b.PollSessionAlerts().Open[0]
 if old.Stage!="emerging"||!b.AcknowledgeSessionAlert(old.Code,old.Revision){t.Fatal(old)}
 n,ok:=b.ClaimSessionNotice();if !ok{t.Fatal(n)}
 for i:=0;i<3;i++{b.observe(auditPressure)}
 next:=b.PollSessionAlerts().Open[0]
 if next.Revision<=old.Revision||!next.AcknowledgedAt.IsZero()||next.Stage!="active"{t.Fatal(next)}
 if b.AcknowledgeSessionAlert(old.Code,old.Revision){t.Fatal("stale ack")}
 if !b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 if r:=b.PollSessionAlerts();!r.Open[0].LastAcceptedAt.IsZero(){t.Fatal("stale acceptance",r)}
 n,ok=b.ClaimSessionNotice();if !ok||!b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 if r:=b.PollSessionAlerts();r.Open[0].LastAcceptedAt.IsZero(){t.Fatal(r)}
 now=now.Add(-time.Second)
 if b.AcknowledgeSessionAlert(next.Code,next.Revision){t.Fatal("rollback ack")}
}
func TestSessionReminderInFlightSuppression(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 x:=b.PollSessionAlerts().Open[0]
 n,ok:=b.ClaimSessionNotice();if !ok||!b.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal(n)}
 now=now.Add(sessionFirstReminder);b.observe(auditVerificationFailure);b.PollSessionAlerts()
 if r:=b.EnqueueSessionReminders();r.Enqueued!=1{t.Fatal(r)}
 n,ok=b.ClaimSessionNotice();if !ok||n.Transition.Kind!="reminder"{t.Fatal(n)}
 if !b.AcknowledgeSessionAlert(x.Code,x.Revision){t.Fatal("ack")}
 if !b.FinishSessionNotice(n.ID,n.Attempts,false){t.Fatal("in-flight finish")}
 if _,s:=b.SessionNoticeQueue();s.Pending!=0||s.InFlight!=0{t.Fatal(s)}
}
