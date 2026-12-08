package managementqueue

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "runtime"
 "time"
)

const sessionCheckpointVersion=1
const sessionCheckpointBytes=128*1024

// SessionAlertCheckpoint is an explicit point-in-time copy, not a write-ahead
// log. Only trusted platform operators may access it.
type SessionAlertCheckpoint struct{
 Version int
 SavedAt time.Time
 Sequence uint64
 Alerts [sessionAlertKinds]SessionAlert
 Notices [sessionNoticeLimit]SessionNotice
}
func checkpointAlertValid(x SessionAlert,seq uint64,saved time.Time)bool{
 known:=false
 for _,code:=range sessionAlertCodes{if x.Code==code{known=true;break}}
 if !known||x.Revision==0||x.Revision>seq||alertRank(x.Stage)==0||x.OpenedAt.IsZero()||x.LastSeenAt.Before(x.OpenedAt)||x.LastSeenAt.After(saved){return false}
 if (x.Code=="clock_regression")!=(x.Stage=="data_quality"){return false}
 if x.Severity!="high"&&x.Severity!="medium"{return false}
 if len(x.RecommendedAction)==0||len(x.RecommendedAction)>512||x.Reminders<0||x.Reminders>sessionReminderLimit{return false}
 for _,v:=range []time.Time{x.AcknowledgedAt,x.LastAcceptedAt}{if !v.IsZero()&&(v.Before(x.OpenedAt)||v.After(saved)){return false}}
 return true
}
func validateSessionCheckpoint(c SessionAlertCheckpoint)bool{
 if c.Version!=sessionCheckpointVersion||c.SavedAt.IsZero(){return false}
 for i,x:=range c.Alerts{
  if x.Code==""{if x!=(SessionAlert{}){return false};continue}
  if x.Code!=sessionAlertCodes[i]||!checkpointAlertValid(x,c.Sequence,c.SavedAt){return false}
 }
 ids:=make(map[uint64]bool,sessionNoticeLimit)
 flight:=0
 for _,n:=range c.Notices{
  if n.ID==0{if n!=(SessionNotice{}){return false};continue}
  if n.ID>c.Sequence||ids[n.ID]||!checkpointAlertValid(n.Transition.Alert,c.Sequence,c.SavedAt)||n.Transition.Alert.Revision>n.ID{return false}
  ids[n.ID]=true
  switch n.Transition.Kind{
  case "opened","escalated":if n.ID!=n.Transition.Alert.Revision{return false}
  case "recovery_observed","reminder":if n.ID<=n.Transition.Alert.Revision{return false}
  default:return false
  }
  switch n.State{
  case "pending":
   if n.Attempts<0||n.Attempts>=sessionNoticeAttempts||n.DueAt.IsZero()||!n.LeaseUntil.IsZero(){return false}
  case "in_flight":
   flight++
   if n.Attempts<1||n.Attempts>sessionNoticeAttempts||n.DueAt.IsZero()||n.LeaseUntil.IsZero(){return false}
  case "dead":
   if n.Attempts!=sessionNoticeAttempts||!n.DueAt.IsZero()||!n.LeaseUntil.IsZero(){return false}
  case "reconciliation_required":
   if n.Attempts<0||n.Attempts>sessionNoticeAttempts||!n.DueAt.IsZero()||!n.LeaseUntil.IsZero(){return false}
  default:return false
  }
 }
 return flight<=1
}
func checkpointPath(path string)bool{return filepath.IsAbs(path)&&filepath.Clean(path)==path}

// ReadSessionAlertCheckpoint never initializes or overwrites a missing or
// corrupt checkpoint. Caller owns a private local path and single writer.
func ReadSessionAlertCheckpoint(path string)(SessionAlertCheckpoint,error){
 var zero SessionAlertCheckpoint
 if !checkpointPath(path){return zero,errors.New("absolute clean checkpoint path required")}
 info,e:=os.Lstat(path);if e!=nil{return zero,e}
 if !info.Mode().IsRegular()||info.Size()>sessionCheckpointBytes||(runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0){return zero,errors.New("invalid checkpoint file")}
 f,e:=os.Open(path);if e!=nil{return zero,e};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,sessionCheckpointBytes+1))
 if e!=nil{return zero,e}
 if len(raw)>sessionCheckpointBytes{return zero,errors.New("checkpoint too large")}
 var env sessionArchiveEnvelope
 if e=archiveDecode(raw,&env);e!=nil{return zero,errors.New("invalid checkpoint envelope")}
 sum:=sha256.Sum256(env.Payload)
 if hex.EncodeToString(sum[:])!=env.SHA256{return zero,errors.New("checkpoint checksum mismatch")}
 var c SessionAlertCheckpoint
 if e=archiveDecode(env.Payload,&c);e!=nil||!validateSessionCheckpoint(c){return zero,errors.New("invalid checkpoint state")}
 return c,nil
}

// SaveSessionAlertCheckpoint must be serialized by the trusted caller with
// other saves to this path. Snapshot is coherent, but later changes are not
// persisted automatically. Never treat it as a durable delivery commit.
func(b *SessionBroker)SaveSessionAlertCheckpoint(path string)error{
 if b==nil||!checkpointPath(path){return errors.New("invalid checkpoint target")}
 a:=&b.audit
 a.mu.Lock()
 now:=b.now().UTC();a.advance(now)
 if a.clockRegression{a.mu.Unlock();return errors.New("unreliable checkpoint clock")}
 c:=SessionAlertCheckpoint{sessionCheckpointVersion,now,a.noticeSequence,a.alerts,a.notices}
 a.mu.Unlock()
 if !validateSessionCheckpoint(c){return errors.New("invalid checkpoint state")}
 previous,e:=ReadSessionAlertCheckpoint(path)
 if e!=nil&&!os.IsNotExist(e){return e}
 if e==nil&&(now.Before(previous.SavedAt)||c.Sequence<previous.Sequence){return errors.New("checkpoint chronology regressed")}
 payload,e:=json.Marshal(c);if e!=nil{return e}
 sum:=sha256.Sum256(payload)
 raw,e:=json.Marshal(sessionArchiveEnvelope{Payload:payload,SHA256:hex.EncodeToString(sum[:])})
 if e!=nil{return e}
 if len(raw)>sessionCheckpointBytes{return errors.New("checkpoint too large")}
 return writeSessionPrivateFile(path,raw)
}

// RecoverSessionAlertCheckpoint creates a fresh broker, never mutates an
// existing one. Saved acknowledgments remain historical in the checkpoint;
// restored alerts require fresh acknowledgment and evidence. Every retained
// notice is quarantined because its post-checkpoint outcome is unknown.
func RecoverSessionAlertCheckpoint(acquire PrincipalPool,path string)(*SessionBroker,error){
 return recoverSessionCheckpointAt(acquire,path,time.Now().UTC())
}
func recoverSessionCheckpointAt(acquire PrincipalPool,path string,now time.Time)(*SessionBroker,error){
 c,e:=ReadSessionAlertCheckpoint(path);if e!=nil{return nil,e}
 if now.IsZero()||now.Before(c.SavedAt){return nil,errors.New("checkpoint from future")}
 b,e:=NewSessionBroker(acquire);if e!=nil{return nil,e}
 a:=&b.audit
 a.advance(now)
 a.noticeSequence=c.Sequence
 a.alerts=c.Alerts
 for i:=range a.alerts{
  x:=&a.alerts[i];if x.Code==""{continue}
  x.LastSeenAt=now
  x.AcknowledgedAt=time.Time{}
  x.LastAcceptedAt=time.Time{}
  // Do not restart a reminder chain from possibly stale receiver acceptance.
  x.Reminders=sessionReminderLimit
 }
 a.notices=c.Notices
 for i:=range a.notices{
  n:=&a.notices[i];if n.ID==0{continue}
  n.State="reconciliation_required"
  n.DueAt=time.Time{}
  n.LeaseUntil=time.Time{}
 }
 return b,nil
}

// DiscardReconciledSessionNotice removes quarantined evidence only after a
// trusted operator reconciles it externally. It does not imply acceptance.
func(b *SessionBroker)DiscardReconciledSessionNotice(id uint64)bool{
 if b==nil||id==0{return false}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 for i:=range a.notices{
  n:=&a.notices[i]
  if n.ID==id&&n.State=="reconciliation_required"{*n=SessionNotice{};return true}
 }
 return false
}
