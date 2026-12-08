package managementqueue

import (
 "context"
 "crypto/rand"
 "database/sql"
 "encoding/json"
 "errors"
 "fmt"
 "regexp"
 "time"
)

var platformLabUUID=regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")
func validPlatformLabUUID(s string)bool{
 return platformLabUUID.MatchString(s)&&s!="00000000-0000-0000-0000-000000000000"
}
func newPlatformLabUUID()(string,error){
 var v [16]byte
 if _,e:=rand.Read(v[:]);e!=nil{return "",e}
 v[6]=(v[6]&15)|64
 v[8]=(v[8]&63)|128
 return fmt.Sprintf("%x-%x-%x-%x-%x",v[:4],v[4:6],v[6:8],v[8:10],v[10:]),nil
}

// PlatformLabPublication is an immutable point-in-time export for the
// disposable store. Retry the SAME object after an ambiguous commit.
// It is not a durable binding of broker mutation to database commit.
type PlatformLabPublication struct{
 id string
 expected int64
 snapshot,notice []byte
}
func(b *SessionBroker)PreparePlatformLabPublication(expected int64,noticeID uint64)(PlatformLabPublication,error){
 var out PlatformLabPublication
 if b==nil||expected<0||noticeID==0{return out,errors.New("invalid publication")}
 a:=&b.audit
 a.mu.Lock()
 now:=b.now().UTC();a.advance(now)
 c:=SessionAlertCheckpoint{sessionCheckpointVersion,now,a.noticeSequence,a.alerts,a.notices}
 var chosen SessionNotice
 for _,n:=range a.notices{if n.ID==noticeID&&n.State=="pending"{chosen=n;break}}
 unreliable:=a.clockRegression
 a.mu.Unlock()
 if unreliable||chosen.ID==0||!validateSessionCheckpoint(c){return out,errors.New("publication evidence unavailable")}
 snapshot,e:=json.Marshal(c);if e!=nil{return out,e}
 notice,e:=json.Marshal(chosen.Transition);if e!=nil{return out,e}
 if len(snapshot)>sessionCheckpointBytes||len(notice)>8192{return out,errors.New("publication too large")}
 id,e:=newPlatformLabUUID();if e!=nil{return out,e}
 return PlatformLabPublication{id,expected,snapshot,notice},nil
}
type PlatformLabCommit struct{ Revision int64; Replayed bool }
type PlatformLabClaim struct{
 ID string
 Payload []byte
 Attempt int
 Token string
 ExpiresAt time.Time
}
type PlatformLabReceipt struct{
 ID string
 AcceptedAt time.Time
 Replayed bool
}
type PlatformLabStep struct{ Claimed,Accepted,ReceiptReplayed bool }

// PlatformLabRuntime uses three independently provisioned restricted pools.
// It does not authenticate them, open connections, start a loop, or expose
// a route. Only the isolated SQL contract is supported.
type PlatformLabRuntime struct{writer,worker,receiver *sql.DB}
func NewPlatformLabRuntime(writer,worker,receiver *sql.DB)(*PlatformLabRuntime,error){
 if writer==nil||worker==nil||receiver==nil||writer==worker||writer==receiver||worker==receiver{return nil,errors.New("separate restricted platform pools required")}
 return &PlatformLabRuntime{writer,worker,receiver},nil
}
func(r *PlatformLabRuntime)Read(ctx context.Context)(int64,[]byte,error){
 var revision int64
 var snapshot []byte
 e:=r.writer.QueryRowContext(ctx,"SELECT revision,snapshot FROM nx_platform_tx_lab.read_state()").Scan(&revision,&snapshot)
 if e!=nil{return 0,nil,e}
 if revision<0||len(snapshot)==0||len(snapshot)>sessionCheckpointBytes{return 0,nil,errors.New("invalid stored state")}
 return revision,snapshot,nil
}
func(r *PlatformLabRuntime)Publish(ctx context.Context,p PlatformLabPublication)(PlatformLabCommit,error){
 var out PlatformLabCommit
 if !validPlatformLabUUID(p.id)||p.expected<0||len(p.snapshot)==0||len(p.snapshot)>sessionCheckpointBytes||len(p.notice)==0||len(p.notice)>8192{return out,errors.New("invalid publication")}
 tx,e:=r.writer.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return out,e}
 defer tx.Rollback()
 if e=tx.QueryRowContext(ctx,"SELECT revision,replayed FROM nx_platform_tx_lab.commit_state($1::uuid,$2,$3,$4)",p.id,p.expected,p.snapshot,p.notice).Scan(&out.Revision,&out.Replayed);e!=nil{return PlatformLabCommit{},e}
 if e=tx.Commit();e!=nil{return PlatformLabCommit{},e}
 return out,nil
}
func(r *PlatformLabRuntime)Claim(ctx context.Context)(PlatformLabClaim,bool,error){
 var c PlatformLabClaim
 tx,e:=r.worker.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return c,false,e}
 defer tx.Rollback()
 e=tx.QueryRowContext(ctx,"SELECT operation_id::text,notice,attempt,token::text,expires_at FROM nx_platform_tx_lab.claim_notice()").Scan(&c.ID,&c.Payload,&c.Attempt,&c.Token,&c.ExpiresAt)
 if e==sql.ErrNoRows{
  // Expiry recovery may have written rows even without a new lease.
  return PlatformLabClaim{},false,tx.Commit()
 }
 if e!=nil{return PlatformLabClaim{},false,e}
 if !validPlatformLabUUID(c.ID)||!validPlatformLabUUID(c.Token)||len(c.Payload)==0||len(c.Payload)>8192||c.Attempt<1||c.Attempt>3||c.ExpiresAt.IsZero(){return PlatformLabClaim{},false,errors.New("invalid claimed notice")}
 if e=tx.Commit();e!=nil{return PlatformLabClaim{},false,e}
 return c,true,nil
}
func(r *PlatformLabRuntime)Accept(ctx context.Context,c PlatformLabClaim)(PlatformLabReceipt,error){
 var receipt PlatformLabReceipt
 if !validPlatformLabUUID(c.ID)||len(c.Payload)==0||len(c.Payload)>8192{return receipt,errors.New("invalid receiver envelope")}
 tx,e:=r.receiver.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return receipt,e}
 defer tx.Rollback()
 if e=tx.QueryRowContext(ctx,"SELECT receipt_id::text,accepted_at,replayed FROM nx_platform_tx_lab.accept_notice($1::uuid,$2)",c.ID,c.Payload).Scan(&receipt.ID,&receipt.AcceptedAt,&receipt.Replayed);e!=nil{return PlatformLabReceipt{},e}
 if !validPlatformLabUUID(receipt.ID)||receipt.AcceptedAt.IsZero(){return PlatformLabReceipt{},errors.New("invalid receipt")}
 if e=tx.Commit();e!=nil{return PlatformLabReceipt{},e}
 return receipt,nil
}
func(r *PlatformLabRuntime)Finish(ctx context.Context,c PlatformLabClaim,receipt PlatformLabReceipt)(bool,error){
 if !validPlatformLabUUID(c.ID)||!validPlatformLabUUID(c.Token)||!validPlatformLabUUID(receipt.ID)||c.Attempt<1||c.Attempt>3{return false,errors.New("invalid completion")}
 tx,e:=r.worker.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return false,e}
 defer tx.Rollback()
 var ok bool
 if e=tx.QueryRowContext(ctx,"SELECT nx_platform_tx_lab.finish_receipted_notice($1::uuid,$2,$3::uuid,$4::uuid)",c.ID,c.Attempt,c.Token,receipt.ID).Scan(&ok);e!=nil{return false,e}
 if e=tx.Commit();e!=nil{return false,e}
 return ok,nil
}
// RunOnce makes one attempt. An ambiguous receiver or finish outcome is
// left for lease expiry and replay; it never invents acceptance.
func(r *PlatformLabRuntime)RunOnce(ctx context.Context)(PlatformLabStep,error){
 var result PlatformLabStep
 c,ok,e:=r.Claim(ctx);if e!=nil||!ok{return result,e}
 result.Claimed=true
 receipt,e:=r.Accept(ctx,c);if e!=nil{return result,e}
 result.ReceiptReplayed=receipt.Replayed
 ok,e=r.Finish(ctx,c,receipt);if e!=nil{return result,e}
 if !ok{return result,errors.New("completion rejected; reconcile")}
 result.Accepted=true
 return result,nil
}
