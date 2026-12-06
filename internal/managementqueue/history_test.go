package managementqueue

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func intPtr(v int64)*int64{return &v}
func TestHistoryContract(t *testing.T){
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 first,second:=now.Add(time.Minute),now.Add(2*time.Minute)
 key:=IncidentCursor{"synthetic","CVE-2099-90001"}
 a:=historyEvidence{HistoryRow:HistoryRow{Revision:4,ActionAt:now,BaselineGeneration:intPtr(1),CatalogRevision:intPtr(2),Outcome:"potential_match_persists",ObservedAt:&first,EvaluationGeneration:intPtr(2)},baseline:true,evidence:true,distinct:true}
 b:=a;b.Outcome="no_current_match_unverified";b.ObservedAt=&second;b.EvaluationGeneration=intPtr(3)
 out,e:=makeHistory(dev(1),"security",key,false,[]historyEvidence{a,b})
 if e!=nil||out.Enabled||len(out.Rows)!=2||out.Rows[0].Revision!=out.Rows[1].Revision{t.Fatal(out,e)}
 raw,e:=json.Marshal(out);if e!=nil{t.Fatal(e)}
 for _,bad:=range []string{"receipt","actor","success_rate","root_cause"}{if strings.Contains(string(raw),bad){t.Fatal("unexpected field",bad)}}
 for _,mutate:=range []func(*historyEvidence){
  func(v *historyEvidence){v.Outcome="repaired"},
  func(v *historyEvidence){v.distinct=false},
  func(v *historyEvidence){v.BaselineGeneration=nil},
  func(v *historyEvidence){v.ObservedAt=&now},
  func(v *historyEvidence){v.EvaluationGeneration=intPtr(1)},
  func(v *historyEvidence){v.CatalogRevision=nil},
  func(v *historyEvidence){v.Revision=33},
 }{bad:=a;mutate(&bad);if _,e=makeHistory(dev(1),"security",key,true,[]historyEvidence{bad});e==nil{t.Fatal("invalid history accepted",bad)}}
 for _,bad:=range [][]historyEvidence{{a,a},{b,a},{a,b,a}}{if _,e=makeHistory(dev(1),"security",key,true,bad);e==nil{t.Fatal("invalid action ordering accepted",bad)}}
 warning:=IncidentCursor{"native","EW-RESTART"}
 legacy:=historyEvidence{HistoryRow:HistoryRow{Revision:1,ActionAt:now,Outcome:"legacy_baseline_unavailable"}}
 pending:=historyEvidence{HistoryRow:HistoryRow{Revision:4,ActionAt:now,BaselineGeneration:intPtr(2),Outcome:"no_recorded_eligible_observation"},baseline:true}
 if p,e:=makeHistory(dev(1),"reliability",warning,true,[]historyEvidence{legacy,pending});e!=nil||len(p.Rows)!=2{t.Fatal(p,e)}
 if _,e=makeHistory(dev(1),"security",key,true,[]historyEvidence{legacy});e==nil{t.Fatal("legacy security baseline accepted")}
 empty,e:=makeHistory(dev(1),"reliability",warning,true,nil);if e!=nil||empty.Rows==nil||len(empty.Rows)!=0{t.Fatal(empty,e)}
}
