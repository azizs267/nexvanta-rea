package managementqueue

import (
 "bytes"
 "context"
 "database/sql"
 "errors"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestDashboardContract(t *testing.T){
 if _,e:=NewDashboardHandler(nil);e==nil{t.Fatal("missing resolver")}
 calls,releases:=0,0
 f:=&fixture{allowed:true,kind:"reliability"}
 h,e:=NewDashboardHandler(func(_ context.Context,r *http.Request)(*sql.DB,func(),error){
  calls++
  if _,ok:=r.Context().Deadline();!ok{t.Fatal("missing deadline")}
  if r.Header.Get("Authorization")!="fixture-session"{return nil,nil,errors.New("private resolver error")}
  db:=sql.OpenDB(connector{f});return db,func(){releases++;db.Close()},nil
 });if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{method,path,body string;status int}{
  {"POST",DashboardPath,"",405},{"GET","/other","",404},{"GET",DashboardPath,"payload",400},
  {"GET",DashboardPath+"?tenant_id=x","",400},{"GET",DashboardPath+"?kind=reliability&kind=security","",400},
  {"GET",DashboardPath+"?view=incidents&device="+dev(1)+"&after_source=native","",400},
  {"GET",DashboardPath+"?view=history&device="+dev(1)+"&source=native","",400},
  {"GET",DashboardPath+"?view=history&device="+dev(1)+"&source=native&issue=EW-APP&after_issue=EW-APP","",400},
  {"GET",DashboardPath+"?kind=security&after_device="+dev(1),"",400},
  {"GET",DashboardPath+"?view=other","",400},{"GET",DashboardPath+"?"+strings.Repeat("x",513),"",400},
 }{
  w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest(tc.method,tc.path,strings.NewReader(tc.body)))
  if w.Code!=tc.status||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("X-Frame-Options")!="DENY"||!strings.Contains(w.Header().Get("Content-Security-Policy"),"default-src 'none'"){t.Fatal(tc,w.Code,w.Body.String())}
 }
 if calls!=0{t.Fatal("invalid request reached resolver")}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",DashboardPath,nil))
 if w.Code!=401||strings.Contains(w.Body.String(),"private"){t.Fatal(w.Code,w.Body.String())}
 r:=httptest.NewRequest("GET",DashboardPath,nil);r.Header.Set("Authorization","fixture-session")
 w=httptest.NewRecorder();h.ServeHTTP(w,r)
 for _,s:=range []string{"NEXVANTA | Operations Center",dev(2),"evaluated_recently","view=incidents","not total endpoints"}{if !strings.Contains(w.Body.String(),s){t.Fatal("missing content",s,w.Body.String())}}
 if w.Code!=200||w.Header().Get("Content-Type")!="text/html; charset=utf-8"||calls!=2||releases!=1||!f.committed||strings.Contains(w.Body.String(),"<script"){t.Fatal(w.Code,calls,releases)}
}
func TestDashboardEscapingAndLinks(t *testing.T){
 var b bytes.Buffer
 p:=Page{Kind:"reliability",Rows:[]Row{{Cursor:Cursor{Device:dev(1),Source:"native"},State:"<script>alert(1)</script>",Generation:1}},Limitation:"<img src=x onerror=alert(1)>"}
 e:=dashboardTemplate.Execute(&b,dashboardData{View:"queue",Kind:"reliability",Queue:&p,Next:nextQueueLink("reliability",&p.Rows[0].Cursor)})
 if e!=nil{t.Fatal(e)}
 html:=b.String()
 if strings.Contains(html,"<script>")||strings.Contains(html,"<img src=x")||!strings.Contains(html,"&lt;script&gt;")||!strings.Contains(html,"after_source=native")||!strings.Contains(html,"Next page"){t.Fatal("unsafe or incomplete HTML",html)}
 for _,v:=range []string{dashboardLink("history","security",dev(1),"native","CVE-2099-90001"),nextIncidentLink("security",dev(1),&IncidentCursor{"native","CVE-2099-90001"})}{
  q:=strings.SplitN(v,"?",2);if len(q)!=2||q[0]!=DashboardPath{t.Fatal(v)}
  if _,e=parseDashboard(q[1]);e!=nil{t.Fatal(v,e)}
 }
}
