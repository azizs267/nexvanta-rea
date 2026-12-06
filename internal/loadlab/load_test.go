// Opt-in isolated CI workload. No external targets or real device telemetry.
package loadlab

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"runtime"
	"sort"
	"sync"
	"testing"
	"time"

	"eop.local/s1lab/internal/ingestion"
	"eop.local/s1lab/internal/storage"
	"eop.local/s1lab/internal/worker"
	_ "github.com/lib/pq"
)

const tenant="00000000-0000-0000-0000-000000000701"
const devices=16
const steady=160
const burst=96
const replay=32

func uuid(n int)string{return fmt.Sprintf("00000000-0000-0000-0000-%012d",n)}
func quantile(v []float64,p float64)float64{
	if len(v)==0{return 0}
	x:=append([]float64(nil),v...);sort.Float64s(x)
	i:=int(math.Ceil(p*float64(len(x))))-1
	if i<0{i=0};if i>=len(x){i=len(x)-1}
	return x[i]
}
func TestQuantile(t *testing.T){
	v:=[]float64{4,1,3,2}
	if quantile(v,.5)!=2 || quantile(v,.95)!=4 || quantile(nil,.99)!=0 || v[0]!=4{t.Fatal(v)}
}

// Generate distinct device leaves under a fresh test-only CA.
func certificates(t *testing.T)([]tls.Certificate,*x509.CertPool){
	t.Helper()
	k,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{t.Fatal(e)}
	now:=time.Now()
	ca:=&x509.Certificate{SerialNumber:big.NewInt(1),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign}
	der,e:=x509.CreateCertificate(rand.Reader,ca,ca,&k.PublicKey,k);if e!=nil{t.Fatal(e)}
	root,e:=x509.ParseCertificate(der);if e!=nil{t.Fatal(e)}
	pool:=x509.NewCertPool();pool.AddCert(root)
	out:=[]tls.Certificate{}
	for i:=0;i<devices;i++{
		leafKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{t.Fatal(e)}
		leaf:=&x509.Certificate{SerialNumber:big.NewInt(int64(i+2)),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		b,e:=x509.CreateCertificate(rand.Reader,leaf,root,&leafKey.PublicKey,k);if e!=nil{t.Fatal(e)}
		out=append(out,tls.Certificate{Certificate:[][]byte{b,der},PrivateKey:leafKey})
	}
	return out,pool
}

func labDB(t *testing.T,raw,name,password string,max int)*sql.DB{
	t.Helper()
	u,e:=url.Parse(raw)
	if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.Path!="/nexvanta_test" || u.User==nil || u.Query().Get("sslmode")!="disable"{t.Fatal("disposable loopback database required")}
	if name!=""{u.User=url.UserPassword(name,password)}
	db,e:=sql.Open("postgres",u.String());if e!=nil{t.Fatal("database open failed")}
	db.SetMaxOpenConns(max);db.SetMaxIdleConns(max);t.Cleanup(func(){db.Close()})
	return db
}

type sample struct{ index,code int; id string; ms float64 }
type waveReport struct{
	Name string `json:"wave"`
	Requests int `json:"requests"`
	Created int `json:"created"`
	Duplicates int `json:"duplicates"`
	Backpressure int `json:"backpressure"`
	OtherErrors int `json:"other_errors"`
	Seconds float64 `json:"elapsed_seconds"`
	AcceptedRPS float64 `json:"accepted_rps"`
	P50 float64 `json:"success_p50_ms"`
	P95 float64 `json:"success_p95_ms"`
	P99 float64 `json:"success_p99_ms"`
}
func wave(name string,ids []int,parallel int,interval time.Duration,send func(int)sample)(waveReport,[]sample){
	start:=time.Now()
	jobs:=make(chan int);results:=make(chan sample,len(ids))
	var wg sync.WaitGroup
	for i:=0;i<parallel;i++{wg.Add(1);go func(){defer wg.Done();for id:=range jobs{results<-send(id)}}()}
	for i,id:=range ids{if interval>0 && i>0{time.Sleep(interval)};jobs<-id}
	close(jobs);wg.Wait();close(results)
	r:=waveReport{Name:name,Requests:len(ids),Seconds:time.Since(start).Seconds()}
	out:=[]sample{};lat:=[]float64{}
	for s:=range results{
		out=append(out,s)
		switch s.code{
		case 201:r.Created++;lat=append(lat,s.ms)
		case 200:r.Duplicates++;lat=append(lat,s.ms)
		case 429,503:r.Backpressure++
		default:r.OtherErrors++
		}
	}
	if r.Seconds>0{r.AcceptedRPS=float64(r.Created+r.Duplicates)/r.Seconds}
	r.P50=quantile(lat,.5);r.P95=quantile(lat,.95);r.P99=quantile(lat,.99)
	return r,out
}
func indices(start,count int)[]int{out:=make([]int,count);for i:=range out{out[i]=start+i};return out}

func TestPostgresBoundedLoad(t *testing.T){
	raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if raw==""{t.Skip("disposable PostgreSQL service not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
	owner:=labDB(t,raw,"","",2)
	in:=labDB(t,raw,"nx_test_ingest","disposable-ingest-only",ingestion.MaxConcurrent)
	work:=labDB(t,raw,"nx_test_worker","disposable-worker-only",4)
	if storage.RequireServiceRole(ctx,in,"nexvanta_ingest")!=nil || storage.RequireServiceRole(ctx,work,"nexvanta_worker")!=nil{t.Fatal("restricted roles required")}
	var version int
	if e:=owner.QueryRowContext(ctx,"SELECT max(version) FROM nexvanta.schema_version").Scan(&version);e!=nil || version!=4{t.Fatal("expected disposable schema 4",e)}
	q:=worker.Queue{DB:work}
	s,e:=q.Stats(ctx);if e!=nil || s.Pending!=0 || s.Leased!=0{t.Fatal("prior fixture queue must be drained",s,e)}
	if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.tenant(tenant_id) VALUES($1)",tenant);e!=nil{t.Fatal(e)}
	certs,roots:=certificates(t)
	for i,cert:=range certs{
		d:=uuid(720+i)
		if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint(tenant_id,device_id) VALUES($1,$2)",tenant,d);e!=nil{t.Fatal(e)}
		fp:=sha256.Sum256(cert.Certificate[0])
		if _,e=owner.ExecContext(ctx,"INSERT INTO nexvanta.endpoint_certificate(fingerprint,tenant_id,device_id) VALUES($1,$2,$3)",fp[:],tenant,d);e!=nil{t.Fatal(e)}
	}
	srv:=httptest.NewUnstartedServer(ingestion.New(storage.PostgresInbox{DB:in}))
	srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAndVerifyClientCert,ClientCAs:roots}
	srv.StartTLS();defer srv.Close()
	clients:=[]*http.Client{}
	for _,cert:=range certs{
		tr:=srv.Client().Transport.(*http.Transport).Clone()
		tr.TLSClientConfig.Certificates=[]tls.Certificate{cert}
		tr.MaxIdleConnsPerHost=4
		clients=append(clients,&http.Client{Transport:tr,Timeout:8*time.Second})
		defer tr.CloseIdleConnections()
	}
	n:=time.Now().UTC().Truncate(time.Microsecond)
	send:=func(i int)sample{
		start:=time.Now()
		s:=sample{index:i}
		at:=n.Add(time.Duration(i)*time.Microsecond)
		body:=fmt.Sprintf(`{"source":"synthetic_fixture","samples":[{"at":%q,"cpu_bp":4500,"ram_bp":6000,"os_volume_used_bp":7000}]}`,at.Format(time.RFC3339Nano))
		stream:="performance"
		if i%2==0{stream="heartbeat";body=`{"boot_id":"00000000-0000-0000-0000-000000000001","version":"load-lab","capabilities":["heartbeat"],"policy_revision":0,"spool_depth":0}`}
		req,e:=http.NewRequestWithContext(ctx,"POST",srv.URL+"/lab/v2/telemetry",bytes.NewBufferString(body))
		if e!=nil{return s}
		req.Header.Set("Content-Type","application/json");req.Header.Set("X-Submission-ID",uuid(1000+i));req.Header.Set("X-Telemetry-Stream",stream);req.Header.Set("X-Collected-At",at.Format(time.RFC3339Nano))
		resp,e:=clients[(i/2)%devices].Do(req);if e!=nil{return s}
		defer resp.Body.Close()
		b,e:=io.ReadAll(io.LimitReader(resp.Body,4097));if e!=nil || len(b)>4096{return s}
		s.code=resp.StatusCode;s.ms=float64(time.Since(start))/float64(time.Millisecond)
		if s.code==201 || s.code==200{
			var v struct{ID string `json:"receipt_id"`; Status string `json:"status"`; Duplicate bool `json:"duplicate"`}
			if json.Unmarshal(b,&v)!=nil || v.ID=="" || v.Status!="accepted_not_processed" || v.Duplicate!=(s.code==200){s.code=0;return s}
			s.id=v.ID
		}
		return s
	}
	var memBefore,memAfter runtime.MemStats
	runtime.ReadMemStats(&memBefore)
	receipts:=map[int]string{}
	record:=func(name string,ids []int,parallel int,interval time.Duration)[]int{
		t.Helper()
		r,out:=wave(name,ids,parallel,interval,send)
		b,_:=json.Marshal(r);t.Logf("LOAD_WAVE %s",b)
		if r.OtherErrors!=0{t.Fatal("unexpected request failures",r)}
		missing:=[]int{}
		for _,v:=range out{
			if v.id==""{missing=append(missing,v.index);continue}
			if old,ok:=receipts[v.index];ok && (old!=v.id || v.code!=200){t.Fatal("receipt replay invariant")}
			// A prior uncertain 503 may have committed. Accept the original duplicate receipt;
			// final database cardinality and replay identity remain mandatory.
			receipts[v.index]=v.id
		}
		return missing
	}
	retry:=func(ids []int){
		t.Helper()
		for i:=0;i<3 && len(ids)>0;i++{time.Sleep(time.Second);ids=record(fmt.Sprintf("retry_%d",i+1),ids,8,20*time.Millisecond)}
		if len(ids)!=0{t.Fatal("recovery did not acknowledge all submissions",len(ids))}
	}
	// Deliberate pool starvation: the only connection is held, so admission
	// must time out without an acknowledgement. Release before the paced wave.
	in.SetMaxOpenConns(1)
	held,e:=in.Conn(ctx);if e!=nil{t.Fatal(e)}
	saturated:=send(0)
	held.Close()
	in.SetMaxOpenConns(ingestion.MaxConcurrent)
	in.SetMaxIdleConns(ingestion.MaxConcurrent)
	t.Logf("LOAD_POOL_SATURATION code=%d elapsed_ms=%.2f",saturated.code,saturated.ms)
	if saturated.code!=503 || saturated.id!=""{t.Fatal("expected bounded pool backpressure",saturated)}
	retry(record("paced_50rps",indices(0,steady),8,20*time.Millisecond))
	retry(record("duplicate_replay",indices(0,replay),8,20*time.Millisecond))
	retry(record("burst_48_clients",indices(steady,burst),48,0))
	if len(receipts)!=steady+burst{t.Fatal("receipt cardinality",len(receipts))}
	var inbox,queued int
	if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_inbox WHERE tenant_id=$1",tenant).Scan(&inbox);e!=nil || inbox!=steady+burst{t.Fatal(inbox,e)}
	if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_job WHERE tenant_id=$1 AND status='pending'",tenant).Scan(&queued);e!=nil || queued!=inbox{t.Fatal(queued,e)}
	before,e:=q.Stats(ctx);if e!=nil{t.Fatal(e)}
	start:=time.Now()
	var wg sync.WaitGroup
	fail:=make(chan error,4)
	for i:=0;i<4;i++{wg.Add(1);go func(){defer wg.Done();for {
		c,stop:=context.WithTimeout(ctx,5*time.Second);ok,e:=q.Step(c);stop()
		if e!=nil{fail<-e;return}
		if !ok{return}
	}}()}
	wg.Wait();close(fail)
	for e:=range fail{t.Fatal("worker failure",e)}
	elapsed:=time.Since(start).Seconds()
	after,e:=q.Stats(ctx);if e!=nil || after.Pending!=0 || after.Leased!=0 || after.Processed-before.Processed!=int64(inbox){t.Fatal("backlog not recovered",after,e)}
	var processed,projections int
	var p50,p95,p99 float64
	e=owner.QueryRowContext(ctx,`SELECT count(*),percentile_cont(.5) WITHIN GROUP(ORDER BY extract(epoch FROM finished_at-enqueued_at)*1000),percentile_cont(.95) WITHIN GROUP(ORDER BY extract(epoch FROM finished_at-enqueued_at)*1000),percentile_cont(.99) WITHIN GROUP(ORDER BY extract(epoch FROM finished_at-enqueued_at)*1000) FROM nexvanta.telemetry_job WHERE tenant_id=$1 AND status='processed'`,tenant).Scan(&processed,&p50,&p95,&p99)
	if e!=nil || processed!=inbox{t.Fatal(processed,e)}
	if e=owner.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_projection WHERE tenant_id=$1",tenant).Scan(&projections);e!=nil || projections!=devices*2{t.Fatal(projections,e)}
	runtime.ReadMemStats(&memAfter)
	is,ws:=in.Stats(),work.Stats()
	t.Logf("LOAD_RESULT devices=%d unique=%d processed=%d projections=%d drain_seconds=%.3f drain_rps=%.2f queue_age_before_seconds=%.3f acceptance_to_finish_p50_ms=%.2f p95_ms=%.2f p99_ms=%.2f ingest_pool_waits=%d ingest_pool_wait_ms=%.2f worker_pool_waits=%d worker_pool_wait_ms=%.2f test_process_allocated_bytes=%d test_process_heap_end_bytes=%d go=%s logical_cpus=%d gomaxprocs=%d",devices,inbox,processed,projections,elapsed,float64(processed)/elapsed,before.OldestOutstandingSeconds,p50,p95,p99,is.WaitCount,float64(is.WaitDuration)/float64(time.Millisecond),ws.WaitCount,float64(ws.WaitDuration)/float64(time.Millisecond),memAfter.TotalAlloc-memBefore.TotalAlloc,memAfter.HeapAlloc,runtime.Version(),runtime.NumCPU(),runtime.GOMAXPROCS(0))
}
