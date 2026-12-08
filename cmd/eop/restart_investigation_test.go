package main

import (
 "strings"
 "bytes"
 "testing"
 "time"
)
func TestRestartInvestigationDossier(t *testing.T){
 n:=time.Now().UTC()
 id:=uuid()
 first:=n.Add(-2*time.Hour)
 second:=n.Add(-10*time.Minute)
 code:=uint32(159)
 marker:=unclean(2,first);marker.Bugcheck=&code
 s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,first),marker,boot(3,second),unclean(4,second)},false},n}
 p:=&StoredPerformance{perfInput(id,n),n}
 d:=Device{ID:id,Reliability:s,Performance:p}
 u:=makeUnifiedDiagnostics(d,n)
 r:=u.RestartInvestigation
 if r==nil||r.Status!="repeated_unexpected_candidates"||r.Unexpected24h!=2||len(r.Boots)!=2||r.RootCause!="unknown"{t.Fatal(r)}
 if r.Boots[0].Classification!="bugcheck_associated"||len(r.Boots[0].BugcheckCodes)!=1||r.Boots[0].BugcheckCodes[0]!=159||len(r.Boots[0].Context)!=0{t.Fatal(r.Boots[0])}
 if r.Boots[1].Classification!="unclean_associated"||len(r.Boots[1].BugcheckCodes)!=0||len(r.Boots[1].Context)==0{t.Fatal(r.Boots[1])}
 var out bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&out,u);e!=nil||!strings.Contains(out.String(),"Restart investigation dossier")||!strings.Contains(out.String(),"159"){t.Fatal(e)}
 s.Snapshot.Source=sourceWindows
 r=makeUnifiedDiagnostics(d,n).RestartInvestigation
 for _,b:=range r.Boots{if len(b.Context)!=0{t.Fatal("mixed sources",b)}}
 s.Snapshot.Truncated=true
 r=makeUnifiedDiagnostics(d,n).RestartInvestigation
 if r.Status!="evidence_unavailable"||len(r.Boots)!=0{t.Fatal(r)}
 s.Snapshot.Truncated=false
 r=makeUnifiedDiagnostics(d,n.Add(time.Hour)).RestartInvestigation
 if r.Status!="evidence_unavailable"||len(r.Boots)!=0{t.Fatal(r)}
 d.Disabled=true
 if makeUnifiedDiagnostics(d,n).RestartInvestigation!=nil{t.Fatal("disabled endpoint dossier")}
}
func TestRestartInvestigationAmbiguousBoot(t *testing.T){
 n:=time.Now().UTC()
 id:=uuid()
 at:=n.Add(-10*time.Minute)
 s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,at),boot(2,at.Add(time.Minute)),unclean(3,at)},false},n}
 r:=makeUnifiedDiagnostics(Device{ID:id,Reliability:s},n).RestartInvestigation
 if r==nil||r.Status!="association_incomplete"||r.Unexpected24h!=0||len(r.UnassignedRecords)!=1||len(r.Boots)!=1||r.Boots[0].Classification!="ambiguous_boot_anchors"||len(r.Boots[0].Context)!=0{t.Fatal(r)}
}
