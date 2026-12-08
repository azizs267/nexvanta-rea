package managementqueue

import (
 "context"
 "database/sql"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"
)
func TestPlatformPublicationJournal(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.observe(auditVerificationFailure);b.PollSessionAlerts()
 rows,_:=b.SessionNoticeQueue()
 p,e:=b.PreparePlatformLabPublication(3,rows[0].ID);if e!=nil{t.Fatal(e)}
 path:=filepath.Join(t.TempDir(),"intent.json")
 j,e:=OpenPlatformPublicationJournal(path);if e!=nil{t.Fatal(e)}
 if e=j.Stage(p);e!=nil{t.Fatal(e)}
 j,e=OpenPlatformPublicationJournal(path);if e!=nil{t.Fatal(e)}
 saved,e:=j.read()
 if e!=nil||saved.id!=p.id||saved.expected!=p.expected||string(saved.snapshot)!=string(p.snapshot)||string(saved.notice)!=string(p.notice){t.Fatal("intent changed",e)}
 if e=j.Stage(p);e==nil{t.Fatal("overwrite")}
 if e=os.WriteFile(path,[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 if _,e=OpenPlatformPublicationJournal(path);e==nil{t.Fatal("corrupt intent")}
 if e=j.Stage(p);e==nil{t.Fatal("corrupt overwrite")}
}
func TestPlatformLabWorkerLifecycle(t *testing.T){
 entered:=make(chan struct{})
 w:=&PlatformLabWorker{step:func(ctx context.Context)(PlatformLabStep,error){
  close(entered)
  <-ctx.Done()
  return PlatformLabStep{},ctx.Err()
 }}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 done:=make(chan error,1);go func(){done<-w.Run(ctx)}()
 select{case <-entered:case <-time.After(3*time.Second):t.Fatal("worker did not start")}
 if !w.Health().Running{t.Fatal("not running")}
 if e:=w.Run(ctx);e==nil{t.Fatal("duplicate loop")}
 cancel()
 select{case e:=<-done:if !errors.Is(e,context.Canceled){t.Fatal(e)};case <-time.After(3*time.Second):t.Fatal("worker did not stop")}
 h:=w.Health()
 if h.Running||h.Polls!=1||h.Errors!=1||h.LastOutcome!="error"{t.Fatal(h)}
}
func TestPlatformLabWorkerCounters(t *testing.T){
 w:=&PlatformLabWorker{step:func(context.Context)(PlatformLabStep,error){return PlatformLabStep{Claimed:true,Accepted:true,ReceiptReplayed:true},nil}}
 w.poll(context.Background())
 h:=w.Health()
 if h.Polls!=1||h.Accepted!=1||h.ReceiptReplays!=1||h.Errors!=0||h.LastOutcome!="accepted"||h.LastSuccess.IsZero(){t.Fatal(h)}
}
