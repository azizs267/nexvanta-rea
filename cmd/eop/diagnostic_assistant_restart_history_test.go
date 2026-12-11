package main

import (
 "encoding/json"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestAssistantRestartHistoryProjection(t *testing.T) {
 n:=time.Now().UTC()
 id:=uuid()
 at:=n.Add(-10*time.Minute)
 code:=uint32(159)
 m:=unclean(982345,at);m.Bugcheck=&code
 d:=Device{ID:id,Reliability:&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(982344,at),m},false},n}}
 task:=restartHistoryFixture(n,"synthetic")
 action:=task.History[2].At
 task.History[2].RestartBaseline=&RestartActionBaseline{SourceClass:"synthetic",CollectedAt:action,ReceivedAt:action,Signatures:[]RestartBaselineSignature{{Code:code,BootRecord:982340,EvidenceRecords:[]uint64{982341}}}}
 d.MaintenanceTasks=[]MaintenanceTask{task}
 s:=State{Devices:map[string]Device{id:d}}
 r,status:=makeDiagnosticAssistant(s,DiagnosticAssistantRequest{"compare restart maintenance history",id},n)
 if status!=200||r.Intent!="restart"||len(r.NextChecks)==0||len(r.NextChecks)>aiGatewayCheckLimit||!strings.Contains(r.NextChecks[0],"earlier and later"){t.Fatal(status,r)}
 found:=false
 for _,f:=range r.Facts{if f.Reference=="restart-knowledge:compare_failure_evidence"&&f.SourceClass=="synthetic"{found=true}}
 if !found{t.Fatal(r)}
 raw,e:=json.Marshal(r);if e!=nil{t.Fatal(e)}
 for _,secret:=range []string{id,task.ID,"982340","982341","982344","982345"}{if strings.Contains(string(raw),secret){t.Fatal("assistant exposed raw identity",secret)}}
}

func TestAssistantRestartHistoryGates(t *testing.T) {
 r:=&RestartInvestigationReport{SourceClass:"synthetic",UnassignedRecords:[]uint64{99},MaintenanceContext:&RestartMaintenanceContext{SourceClass:"synthetic",Status:"retained_rule_history",Recommendations:restartknowledge.Recommendations{Status:"review_available",Checks:[]restartknowledge.Recommendation{{Kind:"compare_failure_evidence",Check:"untrusted raw text"}}}}}
 var answer DiagnosticAssistantAnswer
 appendRestartAssistantChecks(&answer,r)
 if len(answer.Facts)!=1||answer.Facts[0].Reference!="restart-knowledge:resolve_association"||len(answer.NextChecks)!=1{t.Fatal(answer)}
 r.UnassignedRecords=nil
 r.MaintenanceContext.SourceClass="native"
 answer=DiagnosticAssistantAnswer{}
 appendRestartAssistantChecks(&answer,r)
 if len(answer.Facts)!=0||len(answer.NextChecks)!=0{t.Fatal(answer)}
 r.MaintenanceContext.SourceClass="synthetic"
 answer=DiagnosticAssistantAnswer{}
 appendRestartAssistantChecks(&answer,r)
 if len(answer.Facts)!=1||len(answer.NextChecks)!=1||strings.Contains(answer.NextChecks[0],"untrusted"){t.Fatal(answer)}
}
