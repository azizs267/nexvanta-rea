package managementqueue

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestQueueHTTPContract(t *testing.T){
 if _,e:=NewQueueHandler(nil);e==nil{t.Fatal("missing resolver accepted")}
 calls,releases:=0,0
 f:=&fixture{allowed:true,kind:"reliability"}
 h,e:=NewQueueHandler(func(_ context.Context,r *http.Request)(*sql.DB,func(),error){
  calls++
  if r.Header.Get("Authorization")!="fixture-session"{return nil,nil,errors.New("private authentication error")}
  db:=sql.OpenDB(connector{f})
  return db,func(){releases++;db.Close()},nil
 })
 if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{method,path,body string;status int}{
  {"POST",QueuePath+"?kind=reliability","",405},
  {"GET","/other?kind=reliability","",404},
  {"GET",QueuePath+"?kind=reliability","data",400},
  {"GET",QueuePath+"?kind=reliability&tenant_id=other","",400},
  {"GET",QueuePath+"?kind=reliability&kind=security","",400},
  {"GET",QueuePath+"?kind=reliability&after_device="+dev(1),"",400},
  {"GET",QueuePath+"?kind=reliability&after_device="+dev(1)+"&after_source=other","",400},
  {"GET",QueuePath+"?kind=unknown","",400},
  {"GET",QueuePath+"?kind=reliability&"+strings.Repeat("x",513),"",400},
 }{
  r:=httptest.NewRequest(tc.method,tc.path,strings.NewReader(tc.body));w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=tc.status||w.Header().Get("Cache-Control")!="no-store"||w.Header().Get("Content-Type")!="application/json"{t.Fatal(tc,w.Code,w.Body.String())}
 }
 if calls!=0{t.Fatal("invalid request reached resolver")}
 r:=httptest.NewRequest("GET",QueuePath+"?kind=reliability",nil);w:=httptest.NewRecorder();h.ServeHTTP(w,r)
 if w.Code!=401||strings.Contains(w.Body.String(),"private authentication error"){t.Fatal(w.Code,w.Body.String())}
 r=httptest.NewRequest("GET",QueuePath+"?kind=reliability&after_device="+dev(1)+"&after_source=synthetic",nil)
 r.Header.Set("Authorization","fixture-session");w=httptest.NewRecorder();h.ServeHTTP(w,r)
 var p Page
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&p)!=nil||len(p.Rows)!=1||p.Rows[0].Device!=dev(2)||calls!=2||releases!=1||!f.committed{t.Fatal(w.Code,w.Body.String(),calls,releases)}
}

func TestQueueHTTPDenialAndRelease(t *testing.T){
 f:=&fixture{allowed:false}
 released:=0
 h,e:=NewQueueHandler(func(context.Context,*http.Request)(*sql.DB,func(),error){
  db:=sql.OpenDB(connector{f});return db,func(){released++;db.Close()},nil
 })
 if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET",QueuePath+"?kind=security",nil))
 if w.Code!=503||released!=1||!f.rolledback||f.queries!=1||strings.Contains(w.Body.String(),"manager"){t.Fatal(w.Code,w.Body.String(),released,f)}
}
