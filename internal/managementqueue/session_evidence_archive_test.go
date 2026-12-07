package managementqueue

import (
 "context"
 "database/sql"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestSessionEvidenceArchiveRestartAndRetention(t *testing.T){
 path:=filepath.Join(t.TempDir(),"history.json")
 a,e:=OpenSessionEvidenceArchive(path);if e!=nil{t.Fatal(e)}
 newBroker:=func()*SessionBroker{
  b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
  return b
 }
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 b:=newBroker();b.now=func()time.Time{return now}
 b.observe(auditAdmitted)
 now=now.Add(auditWindow);b.observe(auditProviderFailure);b.observe(auditAdmitted)
 now=now.Add(auditWindow)
 if ok,e:=a.Capture(b);e!=nil||!ok{t.Fatal(ok,e)}
 if ok,e:=a.Capture(b);e!=nil||ok{t.Fatal("duplicate slot",ok,e)}
 // A fresh broker must not inherit archived operational state.
 b=newBroker();b.now=func()time.Time{return now}
 a,e=OpenSessionEvidenceArchive(path);if e!=nil{t.Fatal(e)}
 rows,e:=a.Captures();if e!=nil||len(rows)!=1||rows[0].Windows[5].ProviderFailure!=1{t.Fatal(rows,e)}
 if b.AuditSnapshot().ProviderFailure!=0||len(b.PollSessionAlerts().Open)!=0{t.Fatal("history restored as live evidence")}
 first:=rows[0].CapturedAt
 for i:=0;i<sessionArchiveLimit;i++{
  now=now.Add(auditWindow);b.observe(auditAdmitted)
  if ok,e:=a.Capture(b);e!=nil||!ok{t.Fatal(ok,e)}
 }
 rows,e=a.Captures()
 if e!=nil||len(rows)!=sessionArchiveLimit||!rows[0].CapturedAt.After(first)||!rows[len(rows)-1].CapturedAt.Equal(now){t.Fatal("retention",e)}
 now=now.Add(-time.Second)
 if ok,e:=a.Capture(b);e==nil||ok{t.Fatal("rollback accepted",ok,e)}
}
func TestSessionEvidenceArchiveRejectsCorruption(t *testing.T){
 dir:=t.TempDir()
 path:=filepath.Join(dir,"history.json")
 if _,e:=OpenSessionEvidenceArchive("relative.json");e==nil{t.Fatal("relative path")}
 if _,e:=OpenSessionEvidenceArchive(dir);e==nil{t.Fatal("directory")}
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.now=func()time.Time{return time.Date(2026,12,6,1,0,0,0,time.UTC)}
 a,e:=OpenSessionEvidenceArchive(path);if e!=nil{t.Fatal(e)}
 if ok,e:=a.Capture(b);e!=nil||!ok{t.Fatal(ok,e)}
 raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 corrupt:=strings.Replace(string(raw),`"Version":1`,`"Version":2`,1)
 if corrupt==string(raw){t.Fatal("fixture not changed")}
 if e=os.WriteFile(path,[]byte(corrupt),0600);e!=nil{t.Fatal(e)}
 if _,e=a.Captures();e==nil{t.Fatal("corruption accepted")}
 if ok,e:=a.Capture(b);e==nil||ok{t.Fatal("corruption overwritten")}
 got,e:=os.ReadFile(path);if e!=nil||string(got)!=corrupt{t.Fatal("archive changed",e)}
 if e=os.WriteFile(path,make([]byte,sessionArchiveBytes+1),0600);e!=nil{t.Fatal(e)}
 if _,e=OpenSessionEvidenceArchive(path);e==nil{t.Fatal("oversize accepted")}
}
