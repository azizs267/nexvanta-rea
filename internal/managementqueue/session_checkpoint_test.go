package managementqueue

import (
 "context"
 "database/sql"
 "os"
 "path/filepath"
 "testing"
 "time"
)

func TestSessionCheckpointRecoveryQuarantines(t *testing.T){
 acquire:=func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession}
 b,e:=NewSessionBroker(acquire);if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 for i:=0;i<3;i++{b.observe(auditProviderFailure)}
 r:=b.PollSessionAlerts()
 if len(r.Open)!=2{t.Fatal(r)}
 x:=r.Open[0]
 if !b.AcknowledgeSessionAlert(x.Code,x.Revision){t.Fatal("ack")}
 n,ok:=b.ClaimSessionNotice();if !ok{t.Fatal("claim")}
 path:=filepath.Join(t.TempDir(),"checkpoint.json")
 if e=b.SaveSessionAlertCheckpoint(path);e!=nil{t.Fatal(e)}
 c,e:=ReadSessionAlertCheckpoint(path)
 if e!=nil||c.Sequence!=2||c.Alerts[1].AcknowledgedAt.IsZero(){t.Fatal(c,e)}
 now=now.Add(time.Minute)
 restored,e:=recoverSessionCheckpointAt(acquire,path,now);if e!=nil{t.Fatal(e)}
 restored.now=func()time.Time{return now}
 if rows,s:=restored.SessionNoticeQueue();len(rows)!=2||s.ReconciliationRequired!=2||s.InFlight!=0||s.Pending!=0{t.Fatal(s)}
 if _,ok=restored.ClaimSessionNotice();ok{t.Fatal("automatic replay")}
 if restored.FinishSessionNotice(n.ID,n.Attempts,true){t.Fatal("old lease accepted")}
 if restored.AuditSnapshot().VerificationFailure!=0{t.Fatal("historical telemetry restored")}
 view:=restored.PlatformSessionOverview()
 if len(view.Alerts)!=2||!view.Alerts[0].AcknowledgedAt.IsZero()||view.Queue.ReconciliationRequired!=2{t.Fatal(view)}
 if !restored.DiscardReconciledSessionNotice(n.ID)||restored.DiscardReconciledSessionNotice(n.ID){t.Fatal("discard fencing")}
 for i:=0;i<3;i++{restored.observe(auditPressure)}
 if r=restored.PollSessionAlerts();len(r.Transitions)!=1||r.Transitions[0].Alert.Revision<=c.Sequence{t.Fatal(r)}
 next,ok:=restored.ClaimSessionNotice();if !ok||next.ID<=c.Sequence{t.Fatal(next)}
 if e=restored.SaveSessionAlertCheckpoint(path);e!=nil{t.Fatal(e)}
}
func TestSessionCheckpointRejectsCorruptionAndFuture(t *testing.T){
 acquire:=func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession}
 b,e:=NewSessionBroker(acquire);if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 path:=filepath.Join(t.TempDir(),"checkpoint.json")
 if _,e=recoverSessionCheckpointAt(acquire,path,now);e==nil{t.Fatal("missing restored")}
 if e=b.SaveSessionAlertCheckpoint(path);e!=nil{t.Fatal(e)}
 if _,e=recoverSessionCheckpointAt(acquire,path,now.Add(-time.Second));e==nil{t.Fatal("future checkpoint")}
 if e=os.WriteFile(path,[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 if _,e=ReadSessionAlertCheckpoint(path);e==nil{t.Fatal("corruption accepted")}
 if e=b.SaveSessionAlertCheckpoint(path);e==nil{t.Fatal("overwrote corruption")}
 raw,e:=os.ReadFile(path);if e!=nil||string(raw)!="corrupt"{t.Fatal(e)}
}
