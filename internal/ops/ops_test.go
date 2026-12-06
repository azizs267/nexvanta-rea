package ops

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)
const token="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
func request(h http.Handler,path,auth,remote string)*httptest.ResponseRecorder{
	r:=httptest.NewRequest("GET",path,nil);r.RemoteAddr=remote
	if auth!=""{r.Header.Set("Authorization","Bearer "+auth)}
	w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
}
func TestOperationalAuthorizationAndCounters(t *testing.T){
	db,e:=sql.Open("postgres","postgres://invalid@127.0.0.1:1/nexvanta_test?sslmode=disable&connect_timeout=1");if e!=nil{t.Fatal(e)};defer db.Close()
	c:=&Counters{}
	h,e:=New(token,"ingress",c,db,func(context.Context)(*Queue,error){return nil,nil});if e!=nil{t.Fatal(e)}
	for _,v:=range []struct{path,auth,remote string;code int}{
		{"/live","","127.0.0.1:1234",401},
		{"/metrics",token,"192.0.2.1:1234",403},
		{"/live",token,"127.0.0.1:1234",200},
		{"/ready",token,"127.0.0.1:1234",503},
		{"/metrics",token,"127.0.0.1:1234",503},
		{"/bad",token,"127.0.0.1:1234",404},
	}{
		w:=request(h,v.path,v.auth,v.remote)
		if w.Code!=v.code || w.Header().Get("Cache-Control")!="no-store" || strings.Contains(w.Body.String(),token) || strings.Contains(w.Body.String(),"invalid@"){t.Fatal(v,w.Code,w.Body.String())}
	}
	for _,code:=range []int{201,200,422,429,503,500}{
		w:=httptest.NewRecorder()
		c.Wrap(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(code)})).ServeHTTP(w,httptest.NewRequest("POST","/",nil))
		if w.Code!=code{t.Fatal(w.Code)}
	}
	if c.Requests.Load()!=6 || c.Accepted.Load()!=1 || c.Duplicates.Load()!=1 || c.Rejected.Load()!=1 || c.Backpressure.Load()!=2 || c.Other.Load()!=1 || c.InFlight.Load()!=0{t.Fatal("counter mismatch")}
}
func TestPostgresOperationsReadiness(t *testing.T){
	raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if raw==""{t.Skip("disposable PostgreSQL not configured")}
	db,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal("database open failed")};defer db.Close()
	c:=&Counters{}
	h,e:=New(token,"worker",c,db,func(context.Context)(*Queue,error){return &Queue{Pending:3,OldestSeconds:61,Quarantined:1},nil});if e!=nil{t.Fatal(e)}
	if w:=request(h,"/ready",token,"127.0.0.1:1234");w.Code!=200{t.Fatal(w.Code)}
	w:=request(h,"/metrics",token,"127.0.0.1:1234")
	var v map[string]any
	if w.Code!=200 || json.Unmarshal(w.Body.Bytes(),&v)!=nil || v["backlog_review"]!=true || v["retained_failure_review"]!=true{t.Fatal(w.Code,w.Body.String())}
	if e=db.Close();e!=nil{t.Fatal(e)}
	if w:=request(h,"/ready",token,"127.0.0.1:1234");w.Code!=503{t.Fatal(w.Code)}
	if w:=request(h,"/live",token,"127.0.0.1:1234");w.Code!=200{t.Fatal(w.Code)}
}
