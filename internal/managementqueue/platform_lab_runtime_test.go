package managementqueue

import (
 "context"
 "database/sql"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "testing"
 "time"

 _ "github.com/lib/pq"
)
func TestPlatformLabPublicationValidation(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.observe(auditVerificationFailure)
 b.PollSessionAlerts()
 rows,_:=b.SessionNoticeQueue()
 if len(rows)!=1{t.Fatal(rows)}
 p,e:=b.PreparePlatformLabPublication(0,rows[0].ID)
 if e!=nil||!validPlatformLabUUID(p.id){t.Fatal(e)}
 var c SessionAlertCheckpoint
 if e=json.Unmarshal(p.snapshot,&c);e!=nil||!validateSessionCheckpoint(c){t.Fatal(e)}
 var tr SessionAlertTransition
 if e=json.Unmarshal(p.notice,&tr);e!=nil||tr.Alert.Code!="principal_verification_failure"{t.Fatal(tr,e)}
 if _,e=b.PreparePlatformLabPublication(-1,rows[0].ID);e==nil{t.Fatal("negative revision")}
 if _,e=b.PreparePlatformLabPublication(0,0);e==nil{t.Fatal("empty notice")}
}
func TestPostgresPlatformLabRuntime(t *testing.T){
 port:=os.Getenv("NEXVANTA_PLATFORM_LAB_PORT")
 if port==""{t.Skip("isolated platform lab not configured")}
 n,e:=strconv.Atoi(port);if e!=nil||n<1||n>65535{t.Fatal("invalid lab port")}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 open:=func(role,password string)*sql.DB{
  t.Helper()
  db,e:=sql.Open("postgres",fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/nx_platform_tx_disposable?sslmode=disable&connect_timeout=3",role,password,n))
  if e!=nil{t.Fatal(e)}
  t.Cleanup(func(){db.Close()});db.SetMaxOpenConns(2)
  if e=db.PingContext(ctx);e!=nil{t.Fatal("restricted lab login unavailable")}
  return db
 }
 writer:=open("nx_platform_writer_login","disposable-platform-writer")
 worker:=open("nx_platform_worker_login","disposable-platform-worker")
 receiver:=open("nx_platform_receiver_login","disposable-platform-receiver")
 r,e:=NewPlatformLabRuntime(writer,worker,receiver);if e!=nil{t.Fatal(e)}
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.observe(auditVerificationFailure)
 b.PollSessionAlerts()
 rows,_:=b.SessionNoticeQueue()
 rev,_,e:=r.Read(ctx);if e!=nil||rev!=5{t.Fatal(rev,e)}
 p,e:=b.PreparePlatformLabPublication(rev,rows[0].ID);if e!=nil{t.Fatal(e)}
 j,e:=OpenPlatformPublicationJournal(filepath.Join(t.TempDir(),"intent.json"));if e!=nil{t.Fatal(e)}
 if e=j.Stage(p);e!=nil{t.Fatal(e)}
 first,e:=j.Replay(ctx,r);if e!=nil||first.Revision!=6||first.Replayed{t.Fatal(first,e)}
 j,e=OpenPlatformPublicationJournal(j.path);if e!=nil{t.Fatal(e)}
 replay,e:=j.Replay(ctx,r);if e!=nil||replay.Revision!=6||!replay.Replayed{t.Fatal(replay,e)}
 stale,e:=b.PreparePlatformLabPublication(rev,rows[0].ID);if e!=nil{t.Fatal(e)}
 if _,e=r.Publish(ctx,stale);e==nil{t.Fatal("stale revision accepted")}
 rev,raw,e:=r.Read(ctx);if e!=nil||rev!=6||string(raw)!=string(p.snapshot){t.Fatal(rev,e)}
 c,ok,e:=r.Claim(ctx);if e!=nil||!ok||c.ID!=p.id{t.Fatal(ok,e)}
 receipt,e:=r.Accept(ctx,c);if e!=nil||receipt.Replayed{t.Fatal(e)}
 repeated,e:=r.Accept(ctx,c);if e!=nil||!repeated.Replayed||receipt.ID!=repeated.ID||!receipt.AcceptedAt.Equal(repeated.AcceptedAt){t.Fatal(e)}
 wrong,e:=newPlatformLabUUID();if e!=nil{t.Fatal(e)}
 if ok,e=r.Finish(ctx,c,PlatformLabReceipt{ID:wrong});e!=nil||ok{t.Fatal("wrong receipt",ok,e)}
 if _,e=worker.ExecContext(ctx,"SELECT nx_platform_tx_lab.finish_notice($1::uuid,$2,$3::uuid,true)",c.ID,c.Attempt,c.Token);e==nil{t.Fatal("boolean completion bypass")}
 if ok,e=r.Finish(ctx,c,receipt);e!=nil||!ok{t.Fatal(ok,e)}
 if ok,e=r.Finish(ctx,c,receipt);e!=nil||ok{t.Fatal("duplicate completion",ok,e)}
 // A second live alert exports a new, distinct operation and exercises RunOnce.
 for i:=0;i<3;i++{b.observe(auditPressure)}
 b.PollSessionAlerts()
 rows,_=b.SessionNoticeQueue()
 var id uint64
 for _,row:=range rows{if row.Transition.Alert.Code=="session_pressure"{id=row.ID}}
 p,e=b.PreparePlatformLabPublication(6,id);if e!=nil{t.Fatal(e)}
 if _,e=r.Publish(ctx,p);e!=nil{t.Fatal(e)}
 step,e:=r.RunOnce(ctx);if e!=nil||!step.Claimed||!step.Accepted||step.ReceiptReplayed{t.Fatal(step,e)}
 if step,e=r.RunOnce(ctx);e!=nil||step.Claimed{t.Fatal(step,e)}
}
