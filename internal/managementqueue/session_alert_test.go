package managementqueue

import (
 "context"
 "database/sql"
 "sync"
 "testing"
 "time"
)

func TestSessionAlertLifecycle(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 for i:=0;i<3;i++{
  now=now.Add(auditWindow);b.observe(auditAdmitted)
  for j:=0;j<i;j++{b.observe(auditPressure)}
 }
 now=now.Add(auditWindow)
 r:=b.PollSessionAlerts()
 if len(r.Open)!=1||len(r.Transitions)!=1||r.Transitions[0].Kind!="opened"||r.Open[0].Stage!="emerging"{t.Fatal(r)}
 if r=b.PollSessionAlerts();len(r.Transitions)!=0{t.Fatal("duplicate",r)}
 for i:=0;i<3;i++{b.observe(auditPressure)}
 r=b.PollSessionAlerts()
 if len(r.Transitions)!=1||r.Transitions[0].Kind!="escalated"||r.Open[0].Stage!="active"{t.Fatal(r)}
 // No activity and skipped windows cannot close an alert.
 now=now.Add(3*auditWindow)
 r=b.PollSessionAlerts()
 if len(r.Open)!=1||len(r.Transitions)!=0{t.Fatal(r)}
 b.observe(auditAdmitted)
 now=now.Add(auditWindow);b.observe(auditAdmitted)
 r=b.PollSessionAlerts()
 if len(r.Open)!=1||len(r.Transitions)!=0{t.Fatal("premature recovery",r)}
 now=now.Add(auditWindow)
 r=b.PollSessionAlerts()
 if len(r.Open)!=0||len(r.Transitions)!=1||r.Transitions[0].Kind!="recovery_observed"{t.Fatal(r)}
 if r=b.PollSessionAlerts();len(r.Transitions)!=0{t.Fatal(r)}
 for i:=0;i<3;i++{b.observe(auditPressure)}
 if r=b.PollSessionAlerts();len(r.Transitions)!=1||r.Transitions[0].Kind!="opened"{t.Fatal(r)}
}
func TestSessionAlertConcurrentAndRollback(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 var wg sync.WaitGroup
 results:=make(chan int,16)
 for i:=0;i<16;i++{wg.Add(1);go func(){defer wg.Done();results<-len(b.PollSessionAlerts().Transitions)}()}
 wg.Wait();close(results)
 n:=0;for count:=range results{n+=count}
 if n!=1{t.Fatal("duplicate concurrent transition",n)}
 now=now.Add(-time.Second)
 r:=b.PollSessionAlerts()
 if len(r.Open)!=2||len(r.Transitions)!=1||r.Transitions[0].Alert.Code!="clock_regression"||r.Transitions[0].Alert.LastSeenAt.Before(now){t.Fatal(r)}
 if r=b.PollSessionAlerts();len(r.Open)!=2||len(r.Transitions)!=0{t.Fatal(r)}
}
func TestSessionAlertRecoveryRequiresCategoryClear(t *testing.T){
 start:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 s:=SessionAuditSnapshot{WindowStart:start,WindowEnd:start.Add(auditWindow)}
 h:=SessionHistoryReport{AsOf:start}
 for i:=range h.Windows{w:=start.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow);h.Windows[i]=SessionHistoryWindow{Start:w,End:w.Add(auditWindow),State:"observed",Admitted:1}}
 alert:=SessionAlert{Code:"provider_failure",LastSeenAt:start.Add(-3*auditWindow)}
 if !alertRecovery(s,h,start,alert){t.Fatal("expected clean evidence")}
 h.Windows[5].ProviderFailure=1
 if alertRecovery(s,h,start,alert){t.Fatal("subthreshold failure is not recovery")}
 h.Windows[5].ProviderFailure=0;s.ProviderFailure=1
 if alertRecovery(s,h,start,alert){t.Fatal("current failure is not recovery")}
 s.ProviderFailure=0;h.Windows[4].Admitted=0
 if alertRecovery(s,h,start,alert){t.Fatal("no admissions")}
}
