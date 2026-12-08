package managementqueue

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "runtime"
 "sync"
)

const platformJournalBytes=256*1024

type platformJournalRecord struct {
 Version int
 ID string
 Expected int64
 Snapshot,Notice []byte
}
func(j platformJournalRecord)publication()(PlatformLabPublication,error){
 var c SessionAlertCheckpoint
 if j.Version!=1||!validPlatformLabUUID(j.ID)||j.Expected<0||len(j.Snapshot)==0||len(j.Snapshot)>sessionCheckpointBytes||
  len(j.Notice)==0||len(j.Notice)>8192||archiveDecode(j.Snapshot,&c)!=nil||!validateSessionCheckpoint(c){
  return PlatformLabPublication{},errors.New("invalid publication journal")
 }
 // Require an exact serialized pending transition from the saved snapshot.
 for _,n:=range c.Notices{
  if n.ID==0||n.State!="pending"{continue}
  raw,e:=json.Marshal(n.Transition)
  if e==nil&&bytes.Equal(raw,j.Notice){return PlatformLabPublication{j.ID,j.Expected,j.Snapshot,j.Notice},nil}
 }
 return PlatformLabPublication{},errors.New("journal notice not in snapshot")
}

// PlatformPublicationJournal holds one immutable publication intent.
// Caller owns a private absolute path and exclusive single-writer access
// across all processes. It deliberately has no automatic clear/replace API.
type PlatformPublicationJournal struct{
 mu sync.Mutex
 path string
}
func OpenPlatformPublicationJournal(path string)(*PlatformPublicationJournal,error){
 if !checkpointPath(path){return nil,errors.New("absolute clean journal path required")}
 j:=&PlatformPublicationJournal{path:path}
 if _,e:=j.read();e!=nil&&!os.IsNotExist(e){return nil,e}
 return j,nil
}
func(j *PlatformPublicationJournal)read()(PlatformLabPublication,error){
 var zero PlatformLabPublication
 info,e:=os.Lstat(j.path);if e!=nil{return zero,e}
 if !info.Mode().IsRegular()||info.Size()>platformJournalBytes||(runtime.GOOS!="windows"&&info.Mode().Perm()&0077!=0){return zero,errors.New("invalid journal file")}
 f,e:=os.Open(j.path);if e!=nil{return zero,e};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,platformJournalBytes+1));if e!=nil{return zero,e}
 if len(raw)>platformJournalBytes{return zero,errors.New("journal too large")}
 var env sessionArchiveEnvelope
 if e=archiveDecode(raw,&env);e!=nil{return zero,errors.New("invalid journal envelope")}
 sum:=sha256.Sum256(env.Payload)
 if hex.EncodeToString(sum[:])!=env.SHA256{return zero,errors.New("journal checksum mismatch")}
 var record platformJournalRecord
 if e=archiveDecode(env.Payload,&record);e!=nil{return zero,errors.New("invalid journal record")}
 return record.publication()
}
// Stage must succeed before any database publication. A preexisting intent,
// including one that committed already, cannot be replaced.
func(j *PlatformPublicationJournal)Stage(p PlatformLabPublication)error{
 if j==nil{return errors.New("journal unavailable")}
 j.mu.Lock();defer j.mu.Unlock()
 if _,e:=os.Lstat(j.path);!os.IsNotExist(e){return errors.New("journal path already exists or unavailable")}
 record:=platformJournalRecord{1,p.id,p.expected,p.snapshot,p.notice}
 if _,e:=record.publication();e!=nil{return e}
 raw,e:=json.Marshal(record);if e!=nil{return e}
 sum:=sha256.Sum256(raw)
 envelope,e:=json.Marshal(sessionArchiveEnvelope{Payload:raw,SHA256:hex.EncodeToString(sum[:])})
 if e!=nil{return e}
 if len(envelope)>platformJournalBytes{return errors.New("journal too large")}
 return writeSessionPrivateFile(j.path,envelope)
}
// Replay reloads the exact UUID, expected revision and bytes. A stale
// uncommitted revision is not rebased automatically; reconcile externally.
func(j *PlatformPublicationJournal)Replay(ctx context.Context,r *PlatformLabRuntime)(PlatformLabCommit,error){
 if j==nil||r==nil{return PlatformLabCommit{},errors.New("journal or runtime unavailable")}
 j.mu.Lock();defer j.mu.Unlock()
 p,e:=j.read();if e!=nil{return PlatformLabCommit{},e}
 return r.Publish(ctx,p)
}
