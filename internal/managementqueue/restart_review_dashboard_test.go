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

func TestRestartDashboardIntegration(t *testing.T){
 n:=time.Date(2026,12,11,0,0,0,0,time.UTC)
 key:=IncidentCursor{"native","EW-RESTART"}
 h,e:=makeHistory(dev(1),"reliability",key,true,[]historyEvidence{{HistoryRow:HistoryRow{Revision:3,ActionAt:n,Outcome:"legacy_baseline_unavailable"}}});if e!=nil{t.Fatal(e)}
 p,e:=makeIncidentPage(dev(1),"reliability",true,nil,[]Incident{{IncidentCursor:key,Stage:"investigating",Revision:4,OpenedAt:n,State:"evaluated_recently",Observation:"present_at_evaluation",Reassessment:"not_requested"}});if e!=nil{t.Fatal(e)}
 r,e:=makeRestartReview(p,h);if e!=nil{t.Fatal(e)}
 var b bytes.Buffer
 if e=dashboardTemplate.Execute(&b,dashboardData{View:"restart-review",Kind:"reliability",Device:dev(1),RestartReview:&r});e!=nil{t.Fatal(e)}
 for _,s:=range []string{"Restart investigation","evaluated_recently","Action revision 3","Open full maintenance history","Root cause: unknown"}{if !strings.Contains(b.String(),s){t.Fatal("missing",s)}}
 b.Reset()
 if e=dashboardTemplate.Execute(&b,dashboardData{View:"incidents",Kind:"reliability",Device:dev(1),Incidents:&p});e!=nil||!strings.Contains(b.String(),"view=restart-review"){t.Fatal(e,b.String())}
 link:=dashboardLink("restart-review","reliability",dev(1),"native","EW-RESTART")
 q:=strings.SplitN(link,"?",2)
 if len(q)!=2{t.Fatal(link)}
 parsed,e:=parseDashboard(q[1]);if e!=nil||parsed.issue!=key{t.Fatal(parsed,e)}
 for _,bad:=range []string{q[1]+"&tenant_id=x",q[1]+"&source=synthetic",strings.Replace(q[1],"EW-RESTART","EW-CPU",1)}{if _,e=parseDashboard(bad);e==nil{t.Fatal(bad)}}
}

func TestRestartDashboardDeniedDatabase(t *testing.T){
 f:=&fixture{allowed:false}
 released:=0
 h,e:=NewDashboardHandler(func(context.Context,*http.Request)(*sql.DB,func(),error){
  db:=sql.OpenDB(connector{f});return db,func(){released++;db.Close()},nil
 });if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder()
 h.ServeHTTP(w,httptest.NewRequest("GET",dashboardLink("restart-review","reliability",dev(1),"native","EW-RESTART"),nil))
 if w.Code!=503||released!=1||f.queries!=1||!f.rolledback||strings.Contains(w.Body.String(),"manager")||w.Header().Get("Cache-Control")!="no-store"{t.Fatal(w.Code,released,f,w.Body.String())}
}
