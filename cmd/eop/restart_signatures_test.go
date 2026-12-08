package main

import (
 "bytes"
 "strings"
 "testing"
 "time"
)
func TestRestartSignatureCatalog(t *testing.T){
 for code,name:=range map[uint32]string{0x9f:"DRIVER_POWER_STATE_FAILURE",0x124:"WHEA_UNCORRECTABLE_ERROR",0x116:"VIDEO_TDR_FAILURE",0x1a:"MEMORY_MANAGEMENT",0x133:"DPC_WATCHDOG_VIOLATION",0x7e:"SYSTEM_THREAD_EXCEPTION_NOT_HANDLED"}{
  r:=lookupRestartSignature(code)
  if r.Name!=name||!strings.HasPrefix(r.Reference,bugcheckReferenceBase)||r.NextCheck==""{t.Fatal(r)}
 }
 if x:=lookupRestartSignature(0xfedcba);x.Area!="unclassified"||x.Reference!=""{t.Fatal(x)}
}
func TestRestartSignatureRecurrenceAndUpdateCounterContext(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 first,second:=n.Add(-2*time.Hour),n.Add(-10*time.Minute)
 code:=uint32(0x9f)
 a,b,c:=unclean(2,first),unclean(4,second),unclean(5,second.Add(time.Second))
 a.Bugcheck=&code;b.Bugcheck=&code;c.Bugcheck=&code
 update:=ReliabilityEvent{Provider:"Microsoft-Windows-WindowsUpdateClient",EventID:19,RecordID:6,At:n.Add(-time.Hour)}
 s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,first),a,update,boot(3,second),b,c},false},n}
 d:=Device{ID:id,Reliability:s}
 u:=makeUnifiedDiagnostics(d,n);r:=u.RestartInvestigation
 if r==nil||len(r.RepeatedSignatures)!=1||r.RootCause!="unknown"{t.Fatal(r)}
 p:=r.RepeatedSignatures[0]
 if p.Code!=code||p.CandidateCount!=2||len(p.BootRecords)!=2{t.Fatal(p)}
 if len(r.Boots[1].Signatures)!=1||len(r.Boots[1].Signatures[0].RecordIDs)!=2{t.Fatal(r.Boots[1])}
 x:=r.Boots[1].UpdateContext
 if x==nil||len(x.RecordIDs)!=1||x.RecordIDs[0]!=6||len(x.EarlierSameCodeBootRecords)!=1||x.EarlierSameCodeBootRecords[0]!=1{t.Fatal(x)}
 var out bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&out,u);e!=nil||!strings.Contains(out.String(),"DRIVER_POWER_STATE_FAILURE")||!strings.Contains(out.String(),"Repeated failure signatures"){t.Fatal(e)}
 other:=uint32(0x124)
 s.Snapshot.Events[len(s.Snapshot.Events)-1].Bugcheck=&other
 r=makeUnifiedDiagnostics(d,n).RestartInvestigation
 if len(r.RepeatedSignatures)!=0||r.Boots[1].SignatureStatus!="multiple_reported_codes_unresolved"||r.Boots[1].UpdateContext==nil||len(r.Boots[1].UpdateContext.EarlierSameCodeBootRecords)!=0{t.Fatal(r)}
 s.Snapshot.Events[len(s.Snapshot.Events)-1].Bugcheck=&code
 s.Snapshot.Events=append(s.Snapshot.Events,unclean(7,n.Add(-5*time.Hour)))
 r=makeUnifiedDiagnostics(d,n).RestartInvestigation
 if r.Status!="association_incomplete"||len(r.RepeatedSignatures)!=0||r.Boots[1].UpdateContext!=nil{t.Fatal(r)}
}
