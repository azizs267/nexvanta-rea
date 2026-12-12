package managementqueue

import (
 "bytes"
 "context"
 "database/sql"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

func TestReliabilityAssistantDashboard(t *testing.T){
 n:=time.Date(2026,12,12,0,0,0,0,time.UTC)
 key:=IncidentCursor{"native","EW-CPU"}
 h,e:=makeHistory(dev(1),"reliability",key,true,[]historyEvidence{{HistoryRow:HistoryRow{Revision:3,ActionAt:n,Outcome:"legacy_baseline_unavailable"}}});if e!=nil{t.Fatal(e)}
 p,e:=makeIncidentPage(dev(1),"reliability",true,nil,[]Incident{{IncidentCursor:key,Stage:"investigating",Revision:4,OpenedAt:n,State:"evaluated_recently",Observation:"present_at_evaluation",Reassessment:"not_requested"}});if e!=nil{t.Fatal(e)}
 answer,e:=makeReliabilityAnswer(p,h,"next-checks");if e!=nil||answer.Status!="answered"||len(answer.Checks)!=2{t.Fatal(answer,e)}
 var b bytes.Buffer
 if e=dashboardTemplate.Execute(&b,dashboardData{View:"reliability-assistant",Kind:"reliability",Device:dev(1),AssistantSource:"native",AssistantIssue:key.Issue,ReliabilityAssistant:&answer});e!=nil{t.Fatal(e)}
 for _,want:=range []string{"CPU pressure","CPU usage","What should I check next?","Open maintenance history"}{if !strings.Contains(b.String(),want){t.Fatal(want,b.String())}}
 q:=strings.SplitN(reliabilityAssistantLink(dev(1),"native",key.Issue,"next-checks"),"?",2)[1]
 if v,e:=parseDashboard(q);e!=nil||v.issue!=key{t.Fatal(v,e)}
 for _,bad:=range []string{q+"&tenant_id=x",q+"&question=current",strings.Replace(q,"EW-CPU","EW-RESTART",1),strings.Replace(q,"next-checks","execute",1)}{if _,e=parseDashboard(bad);e==nil{t.Fatal(bad)}}
 p.Device=dev(2);if _,e=makeReliabilityAnswer(p,h,"current");e==nil{t.Fatal("cross endpoint accepted")}
}

func TestReliabilityAssistantDeniedDatabase(t *testing.T){
 f:=&fixture{allowed:false};releases:=0
 h,e:=NewDashboardHandler(func(context.Context,*http.Request)(*sql.DB,func(),error){db:=sql.OpenDB(connector{f});return db,func(){releases++;db.Close()},nil});if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",reliabilityAssistantLink(dev(1),"native","EW-RAM","current"),nil))
 if w.Code!=503||releases!=1||f.queries!=1||!f.rolledback{t.Fatal(w.Code,releases,f)}
}
