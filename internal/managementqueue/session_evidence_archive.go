package managementqueue

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "runtime"
 "sync"
 "time"
)

const sessionArchiveLimit=24
const sessionArchiveBytes=128*1024
const sessionArchiveVersion=1

// SessionEvidenceCapture contains historical aggregate evidence only.
// It cannot restore live sessions, alerts, notification leases or authority.
type SessionEvidenceCapture struct {
 CapturedAt time.Time
 Windows [sessionHistoryWindows]SessionHistoryWindow
}
type sessionArchiveData struct {
 Version int
 Captures []SessionEvidenceCapture
}
type sessionArchiveEnvelope struct {
 Payload json.RawMessage
 SHA256 string
}

// SessionEvidenceArchive is a bounded single-writer local evidence archive.
// The caller owns an absolute path in a private, trusted directory and must
// ensure no other process or archive instance writes that path. It is not a
// shared filesystem/database or a security boundary against local tampering.
type SessionEvidenceArchive struct {
 mu sync.Mutex
 path string
}
func OpenSessionEvidenceArchive(path string)(*SessionEvidenceArchive,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("absolute clean archive path required")}
 a:=&SessionEvidenceArchive{path:path}
 if _,e:=a.read();e!=nil{return nil,e}
 return a,nil
}
func archiveDecode(raw []byte,v any)error{
 d:=json.NewDecoder(bytes.NewReader(raw))
 d.DisallowUnknownFields()
 if e:=d.Decode(v);e!=nil{return e}
 var extra any
 if e:=d.Decode(&extra);e!=io.EOF{return errors.New("unexpected archive suffix")}
 return nil
}
func validateSessionCapture(c SessionEvidenceCapture)bool{
 if c.CapturedAt.IsZero(){return false}
 anchor:=c.CapturedAt.UTC().Truncate(auditWindow)
 for i,w:=range c.Windows{
  start:=anchor.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow)
  if !w.Start.Equal(start)||!w.End.Equal(start.Add(auditWindow)){return false}
  switch w.State{
  case "observed":
  case "missing","partial","no_activity","clock_unreliable":
   if w.Admitted!=0||w.RequestDenied!=0||w.UnknownSession!=0||w.Pressure!=0||w.ProviderFailure!=0||w.VerificationFailure!=0{return false}
  default:return false
  }
 }
 return true
}
func(a *SessionEvidenceArchive)read()(sessionArchiveData,error){
 empty:=sessionArchiveData{Version:sessionArchiveVersion}
 info,e:=os.Lstat(a.path)
 if os.IsNotExist(e){return empty,nil}
 if e!=nil{return empty,e}
 if !info.Mode().IsRegular()||info.Size()>sessionArchiveBytes{return empty,errors.New("invalid archive file")}
 if runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0{return empty,errors.New("archive permissions too broad")}
 f,e:=os.Open(a.path);if e!=nil{return empty,e};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,sessionArchiveBytes+1))
 if e!=nil{return empty,e}
 if len(raw)>sessionArchiveBytes{return empty,errors.New("archive too large")}
 var env sessionArchiveEnvelope
 if e=archiveDecode(raw,&env);e!=nil{return empty,errors.New("invalid archive envelope")}
 sum:=sha256.Sum256(env.Payload)
 if hex.EncodeToString(sum[:])!=env.SHA256{return empty,errors.New("archive checksum mismatch")}
 var data sessionArchiveData
 if e=archiveDecode(env.Payload,&data);e!=nil||data.Version!=sessionArchiveVersion||len(data.Captures)>sessionArchiveLimit{return empty,errors.New("invalid archive payload")}
 for i,c:=range data.Captures{
  if !validateSessionCapture(c)||i>0&&!c.CapturedAt.UTC().Truncate(auditWindow).After(data.Captures[i-1].CapturedAt.UTC().Truncate(auditWindow)){return empty,errors.New("invalid archive chronology")}
 }
 return data,nil
}
// Captures returns historical data, not a current health report. A missing
// archive is empty; corrupt data returns an error rather than healthy status.
func(a *SessionEvidenceArchive)Captures()([]SessionEvidenceCapture,error){
 if a==nil{return nil,errors.New("archive unavailable")}
 a.mu.Lock();defer a.mu.Unlock()
 data,e:=a.read()
 return data.Captures,e
}
// Capture saves at most one capture per five-minute UTC slot. No scheduler
// is started; the caller explicitly polls. The current partial slot is excluded.
func(a *SessionEvidenceArchive)Capture(b *SessionBroker)(bool,error){
 if a==nil||b==nil{return false,errors.New("archive or broker unavailable")}
 a.mu.Lock();defer a.mu.Unlock()
 history:=b.SessionHistory()
 if history.ClockRegression{return false,errors.New("unreliable observation clock")}
 c:=SessionEvidenceCapture{CapturedAt:history.AsOf,Windows:history.Windows}
 if !validateSessionCapture(c){return false,errors.New("invalid capture")}
 data,e:=a.read();if e!=nil{return false,e}
 if n:=len(data.Captures);n>0{
  last:=data.Captures[n-1].CapturedAt
  if c.CapturedAt.Before(last){return false,errors.New("archive clock regression")}
  if c.CapturedAt.UTC().Truncate(auditWindow).Equal(last.UTC().Truncate(auditWindow)){return false,nil}
 }
 data.Captures=append(data.Captures,c)
 if len(data.Captures)>sessionArchiveLimit{data.Captures=data.Captures[len(data.Captures)-sessionArchiveLimit:]}
 if e=a.write(data);e!=nil{return false,e}
 return true,nil
}
func(a *SessionEvidenceArchive)write(data sessionArchiveData)error{
 payload,e:=json.Marshal(data);if e!=nil{return e}
 sum:=sha256.Sum256(payload)
 raw,e:=json.Marshal(sessionArchiveEnvelope{Payload:payload,SHA256:hex.EncodeToString(sum[:])})
 if e!=nil{return e}
 if len(raw)>sessionArchiveBytes{return errors.New("archive too large")}
 return writeSessionPrivateFile(a.path,raw)
}
// writeSessionPrivateFile requires a caller-controlled private directory and
// single writer. A directory-sync error can follow a successful rename.
func writeSessionPrivateFile(path string,raw []byte)error{
 dir:=filepath.Dir(path)
 f,e:=os.CreateTemp(dir,".session-evidence-*");if e!=nil{return e}
 temp:=f.Name()
 defer os.Remove(temp)
 if _,e=f.Write(raw);e!=nil{f.Close();return e}
 if e=f.Sync();e!=nil{f.Close();return e}
 if e=f.Close();e!=nil{return e}
 if e=os.Rename(temp,path);e!=nil{return e}
 // Unix directory sync improves rename durability. Windows rename and
 // power-loss semantics remain filesystem dependent; do not claim crash ACID.
 if runtime.GOOS!="windows"{
  d,e:=os.Open(dir);if e!=nil{return e}
  e=d.Sync();closeErr:=d.Close()
  if e!=nil{return e}
  if closeErr!=nil{return closeErr}
 }
 return nil
}
