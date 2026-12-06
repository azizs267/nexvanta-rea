package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"eop.local/s1lab/internal/ingestion"
	"eop.local/s1lab/internal/spool"
	"eop.local/s1lab/internal/storage"
	"eop.local/s1lab/internal/telemetry"
	"eop.local/s1lab/internal/worker"
	_ "github.com/lib/pq"
)

func v2TestAgent(t *testing.T)(string,string,tls.Certificate,string){
	t.Helper()
	labDir,_,s,c,token:=lab(t)
	out,dc,_:=device(t,labDir,s,c,token)
	defer dc.CloseIdleConnections()
	cert:=dc.Transport.(*http.Transport).TLSClientConfig.Certificates[0]
	key,e:=keyPEM(cert.PrivateKey.(ed25519.PrivateKey));if e!=nil{t.Fatal(e)}
	dir:=t.TempDir()
	ca,e:=read(labDir,"server-ca.pem");if e!=nil{t.Fatal(e)}
	for n,b:=range map[string][]byte{"agent.pem":[]byte(out.Cert),"agent.key":key,"server-ca.pem":ca,"device-id":[]byte(out.DeviceID)}{
		if e=write(dir,n,b);e!=nil{t.Fatal(e)}
	}
	return labDir,dir,cert,out.DeviceID
}

func v2Records(t *testing.T,dir string)map[string]spool.Record{
	t.Helper()
	out:=map[string]spool.Record{}
	items,e:=os.ReadDir(filepath.Join(dir,"v2-spool"));if e!=nil{t.Fatal(e)}
	for _,item:=range items{
		b,e:=os.ReadFile(filepath.Join(dir,"v2-spool",item.Name()));if e!=nil{t.Fatal(e)}
		var r spool.Record
		if json.Unmarshal(b,&r)!=nil || r.ID+".json"!=item.Name(){t.Fatal("invalid retained record")}
		out[r.Stream]=r
	}
	return out
}

func TestSharedPerformanceParity(t *testing.T){
	n:=time.Now().UTC().Truncate(time.Microsecond)
	id:=uuid()
	for _,change:=range []func(*PerformanceSnapshot){
		func(s *PerformanceSnapshot){},
		func(s *PerformanceSnapshot){s.Samples[0].CPU=-1},
		func(s *PerformanceSnapshot){s.Samples[0].At=n.Add(-31*time.Minute)},
		func(s *PerformanceSnapshot){s.Samples[1].At=s.Samples[0].At},
		func(s *PerformanceSnapshot){s.Source="unknown"},
		func(s *PerformanceSnapshot){s.Samples=nil},
	}{
		p:=perfInput(id,n);change(&p)
		b,e:=json.Marshal(sharedPerformance(p.Source,p.Samples));if e!=nil{t.Fatal(e)}
		_,e=telemetry.DecodePerformance(b,n)
		if (e==nil)!=(validatePerformance(p,n)==nil){t.Fatal("v1/v2 structural parity mismatch")}
	}
	p:=perfInput(id,n)
	b,_:=json.Marshal(sharedPerformance(p.Source,p.Samples))
	if _,e:=telemetry.DecodePerformance(b,n);e!=nil || validatePerformance(p,n.Add(time.Hour))==nil{t.Fatal("delayed replay semantics changed")}
}

func TestV2NativeCapture(t *testing.T){
	if runtime.GOOS!="windows" || os.Getenv("NEXVANTA_NATIVE_WINDOWS_CI")!="1"{t.Skip("explicit native Windows CI required")}
	_,dir,_,_:=v2TestAgent(t)
	if e:=captureV2(dir,"heartbeat",collectPerformance);e!=nil{t.Fatal(e)}
	if e:=captureV2(dir,"performance",collectPerformance);e!=nil{t.Fatal(e)}
	r:=v2Records(t,dir)
	if len(r)!=2{t.Fatal("missing native capture")}
	p,e:=telemetry.DecodePerformance(r["performance"].Payload,r["performance"].Collected)
	if e!=nil || p.Source!=performanceWindows || len(p.Samples)!=1{t.Fatal("invalid native spool sample")}
	if _,e:=telemetry.DecodeHeartbeat(r["heartbeat"].Payload);e!=nil{t.Fatal(e)}
	t.Log("V2_NATIVE_CAPTURE heartbeat=true performance=true spooled=true")
}

func TestPostgresV2AgentReplay(t *testing.T){
	raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if raw==""{t.Skip("disposable PostgreSQL not configured")}
	u,e:=url.Parse(raw)
	if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test"{t.Fatal("disposable loopback DB required")}
	owner,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal("DB open failed")};defer owner.Close()
	u.User=url.UserPassword("nx_test_ingest","disposable-ingest-only")
	in,e:=sql.Open("postgres",u.String());if e!=nil{t.Fatal("DB open failed")};defer in.Close()
	u.User=url.UserPassword("nx_test_worker","disposable-worker-only")
	wdb,e:=sql.Open("postgres",u.String());if e!=nil{t.Fatal("DB open failed")};defer wdb.Close()
	ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
	if storage.RequireServiceRole(ctx,in,"nexvanta_ingest")!=nil || storage.RequireServiceRole(ctx,wdb,"nexvanta_worker")!=nil{t.Fatal("restricted roles required")}
	q:=worker.Queue{DB:wdb}
	s,e:=q.Stats(ctx);if e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal("prior queue not drained")}
	labDir,dir,cert,id:=v2TestAgent(t)
	tenant:=uuid();fp:=sha256.Sum256(cert.Certificate[0])
	if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant);e!=nil{t.Fatal(e)}
	if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,id);e!=nil{t.Fatal(e)}
	if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint_certificate(fingerprint,tenant_id,device_id) VALUES($1,$2,$3)",fp[:],tenant,id);e!=nil{t.Fatal(e)}
	if e=captureV2(dir,"heartbeat",nil);e!=nil{t.Fatal(e)}
	if e=captureV2WithSource(dir,"performance",sourceFixture,func()(PerformanceSample,error){return PerformanceSample{time.Now().UTC(),4500,6000,7000},nil});e!=nil{t.Fatal(e)}
	retained:=v2Records(t,dir)
	if len(retained)!=2{t.Fatal("spool missing")}
	_,tc,e:=newApp(labDir);if e!=nil{t.Fatal(e)}
	tc.ClientAuth=tls.RequireAndVerifyClientCert
	h:=ingestion.New(storage.PostgresInbox{DB:in})
	var lost atomic.Bool
	var duplicates atomic.Int32
	srv:=&http.Server{TLSConfig:tc,Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		rec:=httptest.NewRecorder()
		h.ServeHTTP(rec,r)
		if rec.Code==201 && lost.CompareAndSwap(false,true){w.WriteHeader(503);return}
		if rec.Code==200{duplicates.Add(1)}
		for k,v:=range rec.Header(){w.Header()[k]=v}
		w.WriteHeader(rec.Code);_,_=w.Write(rec.Body.Bytes())
	})}
	ln,e:=net.Listen("tcp","127.0.0.1:8444");if e!=nil{t.Fatal("lab ingress port unavailable")}
	defer ln.Close();defer srv.Close()
	go srv.ServeTLS(ln,"","")
	if e=spoolLab([]string{"spool-replay",dir});e==nil{t.Fatal("lost acknowledgement not simulated")}
	if len(v2Records(t,dir))!=2{t.Fatal("unacknowledged entry removed")}
	for i:=0;i<2;i++{if e=spoolLab([]string{"spool-replay",dir});e!=nil{t.Fatal(e)}}
	if len(v2Records(t,dir))!=0 || duplicates.Load()!=1{t.Fatal("retry did not receive original receipt")}
	for i:=0;i<2;i++{ok,e:=q.Step(ctx);if e!=nil || !ok{t.Fatal("worker failed",e)}}
	if ok,e:=q.Step(ctx);e!=nil || ok{t.Fatal("unexpected extra job",e)}
	var count int
	if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_inbox WHERE tenant_id=$1",tenant).Scan(&count);e!=nil || count!=2{t.Fatal("receipt count mismatch",e)}
	for stream,rec:=range retained{
		var payload []byte;var at time.Time;var status string
		e=owner.QueryRowContext(ctx,`SELECT i.payload,i.collected_at,j.status FROM nexvanta.telemetry_inbox i JOIN nexvanta.telemetry_job j USING(tenant_id,receipt_id) JOIN nexvanta.telemetry_projection p ON p.tenant_id=i.tenant_id AND p.receipt_id=i.receipt_id WHERE i.tenant_id=$1 AND i.device_id=$2 AND i.stream=$3 AND i.submission_id=$4`,tenant,id,stream,rec.ID).Scan(&payload,&at,&status)
		if e!=nil || string(payload)!=string(rec.Payload) || !at.Equal(rec.Collected) || status!="processed"{t.Fatal("projection or exact replay mismatch",stream,e)}
	}
	t.Log("V2_AGENT_REPLAY unique=2 duplicate=1 processed=2 exact_payload=true")
}
