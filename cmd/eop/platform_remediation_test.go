package main

import (
 "context"
 "net/http"
 "path/filepath"
 "testing"
 "time"

 "eop.local/s1lab/internal/selfhealth"
)
func stoppedRecoveryFixture(t *testing.T)*store{
 t.Helper()
 ctx,cancel:=context.WithCancel(context.Background());t.Cleanup(cancel)
 s:=&store{dir:t.TempDir(),s:State{Tenant:"tenant",Site:"site",Devices:map[string]Device{}}}
 client,err:=notificationClient("http://127.0.0.1:19999/notifications");if err!=nil{t.Fatal(err)}
 s.recovery=workerRecoveryRuntime{ctx:ctx,client:client,target:"http://127.0.0.1:19999/notifications",stopToken:uuid()}
 now:=time.Now();s.health.Expect(selfhealth.Notification,now);s.observeCycle(selfhealth.Notification,func()selfhealth.Outcome{return selfhealth.Failed});s.health.Stop(selfhealth.Notification)
 return s
}
func TestRecoveryDryRunAndPersistenceFailure(t *testing.T){
 s:=stoppedRecoveryFixture(t);now:=time.Now().UTC()
 p:=recoveryPlanLocked(s,now);if !p.Eligible||p.StopToken==""{t.Fatal(p)}
 if _,code:=applyWorkerRecoveryLocked(s,WorkerRecoveryRequest{workerRecoveryPolicy,p.StopToken,false},now);code!=409{t.Fatal(code)}
 s.dir=filepath.Join(s.dir,"missing")
 if _,code:=applyWorkerRecoveryLocked(s,WorkerRecoveryRequest{workerRecoveryPolicy,p.StopToken,true},now);code!=503{t.Fatal(code)}
 if s.recovery.running||s.recovery.attempts!=0||len(s.s.WorkerRecovery.Records)!=0{t.Fatal("failed save launched recovery")}
 s.recovery.running=true
 if p=recoveryPlanLocked(s,now);p.Eligible{t.Fatal("running worker eligible")}
}
func TestRecoveryLaunchAndProgress(t *testing.T){
 s:=stoppedRecoveryFixture(t);s.mu.Lock()
 now:=time.Now().UTC();p:=recoveryPlanLocked(s,now)
 r,code:=applyWorkerRecoveryLocked(s,WorkerRecoveryRequest{workerRecoveryPolicy,p.StopToken,true},now)
 if code!=202||r.Status!="restart_authorized"||!s.recovery.running{s.mu.Unlock();t.Fatal(r,code)}
 if _,code=applyWorkerRecoveryLocked(s,WorkerRecoveryRequest{workerRecoveryPolicy,p.StopToken,true},now);code!=409{s.mu.Unlock();t.Fatal(code)}
 s.mu.Unlock()
 deadline:=time.Now().Add(5*time.Second)
 for time.Now().Before(deadline){
  if err:=scanWorkerRecovery(s);err!=nil{t.Fatal(err)}
  s.mu.Lock();status:=s.s.WorkerRecovery.Records[0].Status;s.mu.Unlock()
  if status=="worker_progress_observed"{return}
  time.Sleep(25*time.Millisecond)
 }
 t.Fatal("no fresh worker progress")
}
func TestRecoveryDisabledAndAuthorization(t *testing.T){
 _,_,server,client,_:=lab(t)
 for _,path:=range []string{"/lab/platform-remediation","/lab/platform-remediation-report"}{
  res,err:=client.Get(server.URL+path);if err!=nil{t.Fatal(err)};res.Body.Close();if res.StatusCode!=http.StatusUnauthorized{t.Fatal(res.StatusCode)}
 }
 s:=&store{};if recoveryPlanLocked(s,time.Now()).Eligible{t.Fatal("disabled worker eligible")}
}
