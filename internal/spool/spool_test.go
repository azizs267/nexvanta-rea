package spool

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)
const key="00000000-0000-0000-0000-000000000001"
type roundTrip func(*http.Request)(*http.Response,error)
func(f roundTrip)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func TestSpoolReplayAndBinding(t *testing.T){
	dir:=t.TempDir();cert:=[]byte("lab cert")
	q,e:=Open(dir,cert);if e!=nil{t.Fatal(e)}
	if other,e:=Open(dir,cert);e==nil{other.Close();t.Fatal("concurrent writer")}
	at:=time.Now().UTC().Truncate(time.Microsecond)
	payload:=[]byte("{\"x\":1}")
	if e=q.Enqueue(key,"heartbeat",at,payload);e!=nil{t.Fatal(e)}
	if e=q.Enqueue(key,"heartbeat",at,payload);e!=nil{t.Fatal(e)}
	if e=q.Enqueue(key,"heartbeat",at,[]byte("{}"));e==nil{t.Fatal("conflict allowed")}
	if e=q.Close();e!=nil{t.Fatal(e)}
	q,e=Open(dir,[]byte("different certificate"));if e!=nil{t.Fatal(e)}
	if _,e=q.ReplayOne(context.Background(),nil);e==nil{t.Fatal("wrong binding accepted")}
	q.Close()
	q,e=Open(dir,cert);if e!=nil{t.Fatal(e)};defer q.Close()
	calls:=0
	c:=&http.Client{Transport:roundTrip(func(r *http.Request)(*http.Response,error){
		calls++
		b,e:=io.ReadAll(r.Body)
		if e!=nil || string(b)!=string(payload) || r.URL.String()!=target || r.Header.Get("X-Submission-ID")!=key || r.Header.Get("X-Collected-At")!=at.Format(time.RFC3339Nano){t.Fatal(r,string(b))}
		if calls==1{return nil,errors.New("connection lost")}
		code:=503;body:="{}"
		if calls==3{code=201;body="{\"receipt_id\":null}"}
		if calls==4{code=200;body="{\"receipt_id\":\""+key+"\",\"accepted_at\":\"2026-01-01T00:00:00Z\",\"duplicate\":true,\"status\":\"accepted_not_processed\"}"}
		return &http.Response{StatusCode:code,Body:io.NopCloser(strings.NewReader(body)),Header:make(http.Header)},nil
	})}
	for i:=0;i<3;i++{
		if ok,e:=q.ReplayOne(context.Background(),c);ok || e==nil{t.Fatal(i,ok,e)}
		if _,e=os.Stat(filepath.Join(dir,key+".json"));e!=nil{t.Fatal("lost pending submission")}
	}
	if ok,e:=q.ReplayOne(context.Background(),c);!ok || e!=nil{t.Fatal(ok,e)}
	if ok,e:=q.ReplayOne(context.Background(),c);ok || e!=nil{t.Fatal("not empty",ok,e)}
}
