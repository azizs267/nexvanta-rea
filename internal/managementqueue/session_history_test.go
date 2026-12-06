package managementqueue

import (
 "context"
 "database/sql"
 "testing"
 "time"
)

func TestSessionHistoryRecurrenceAndPressure(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 // First window is partial even if the process was first observed at its boundary.
 b.observe(auditVerificationFailure)
 for i:=1;i<=3;i++{
  now=now.Add(auditWindow)
  for j:=0;j<i+1;j++{b.observe(auditPressure)}
  for j:=0;j<3;j++{b.observe(auditProviderFailure)}
  b.observe(auditAdmitted)
 }
 now=now.Add(auditWindow)
 b.observe(auditVerificationFailure) // current window is excluded.
 r:=b.SessionHistory()
 if r.Windows[2].State!="partial"||r.Windows[3].State!="observed"||r.Windows[5].Pressure!=4{t.Fatal(r)}
 if r.Trends[0].AffectedWindows!=0||r.Trends[1].AffectedWindows!=3||r.Trends[1].ConsecutiveRecent!=3||!r.Trends[1].Recurring||!r.PressureIncreasing{t.Fatal(r)}
 now=now.Add(2*auditWindow)
 r=b.SessionHistory()
 if r.Windows[5].State!="missing"||r.Trends[1].ConsecutiveRecent!=0||r.PressureIncreasing{t.Fatal(r)}
 // A sampled empty window is not proof of recovery.
 now=now.Add(auditWindow)
 r=b.SessionHistory()
 if r.Windows[5].State!="no_activity"{t.Fatal(r)}
 now=now.Add(10*auditWindow)
 r=b.SessionHistory()
 if r.Trends[1].Recurring||r.Trends[1].AffectedWindows!=0{t.Fatal(r)}
}
func TestSessionHistoryClockAndRetention(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 for i:=0;i<12;i++{now=now.Add(auditWindow);b.observe(auditVerificationFailure)}
 r:=b.SessionHistory()
 if r.Trends[0].AffectedWindows!=6||r.Trends[0].ConsecutiveRecent!=6||!r.Trends[0].Recurring{t.Fatal(r)}
 now=now.Add(-time.Second)
 r=b.SessionHistory()
 if !r.ClockRegression||r.Trends[0].Recurring||r.PressureIncreasing{t.Fatal(r)}
 now=now.Add(auditWindow+time.Second)
 r=b.SessionHistory()
 if r.ClockRegression||r.Windows[5].State!="clock_unreliable"||r.Trends[0].ConsecutiveRecent!=0{t.Fatal(r)}
}
