package managementqueue

import (
 "context"
 "database/sql"
 "testing"
 "time"
)

func TestSessionEarlyWarningEmergingAndActive(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 for i:=0;i<3;i++{
  now=now.Add(auditWindow)
  b.observe(auditAdmitted)
  for j:=0;j<i;j++{b.observe(auditPressure);b.observe(auditProviderFailure)}
  for j:=0;j<1+2*i;j++{b.observe(auditUnknownSession)}
 }
 now=now.Add(auditWindow)
 b.observe(auditAdmitted)
 r:=b.SessionEarlyWarning()
 if r.State!="review_required"||len(r.Warnings)!=3{t.Fatal(r)}
 for _,w:=range r.Warnings{if w.Stage!="emerging"{t.Fatal(w)}}
 for i:=0;i<3;i++{b.observe(auditPressure)}
 r=b.SessionEarlyWarning()
 if len(r.Warnings)!=3||r.Warnings[0].Code!="session_pressure"||r.Warnings[0].Stage!="active"{t.Fatal(r)}
 for _,w:=range r.Warnings[1:]{if w.Code=="session_pressure"{t.Fatal("duplicate",w)}}
 now=now.Add(2*auditWindow)
 r=b.SessionEarlyWarning()
 if r.State!="insufficient_evidence"||len(r.Warnings)!=0{t.Fatal(r)}
}
func TestSessionEarlyWarningRecurrenceAndClock(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 for i:=0;i<2;i++{now=now.Add(auditWindow);b.observe(auditVerificationFailure)}
 now=now.Add(auditWindow)
 r:=b.SessionEarlyWarning()
 if r.State!="review_required"||len(r.Warnings)!=1||r.Warnings[0].Stage!="recurring"||r.Warnings[0].Evidence[0].Count!=2{t.Fatal(r)}
 now=now.Add(-time.Second)
 r=b.SessionEarlyWarning()
 if len(r.Warnings)!=1||r.Warnings[0].Stage!="data_quality"{t.Fatal(r)}
}
func TestSessionRiskEvidenceBoundaries(t *testing.T){
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 s:=SessionAuditSnapshot{WindowStart:now,WindowEnd:now.Add(auditWindow),Admitted:1}
 h:=SessionHistoryReport{AsOf:now}
 for i:=range h.Windows{start:=now.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow);h.Windows[i]=SessionHistoryWindow{Start:start,End:start.Add(auditWindow),State:"observed",Admitted:1}}
 if r:=evaluateSessionRisk(s,h,now);r.State!="no_rule_triggered"{t.Fatal(r)}
 h.Windows[4].State="missing"
 if r:=evaluateSessionRisk(s,h,now);r.State!="insufficient_evidence"{t.Fatal(r)}
 h.AsOf=now.Add(-time.Second);s.VerificationFailure=1
 if r:=evaluateSessionRisk(s,h,now);r.State!="insufficient_evidence"||len(r.Warnings)!=0{t.Fatal(r)}
 if cappedDenials(^uint64(0),^uint64(0))!=10{t.Fatal("overflow")}
 var b *SessionBroker
 if r:=b.SessionEarlyWarning();r.State!="insufficient_evidence"{t.Fatal(r)}
}
