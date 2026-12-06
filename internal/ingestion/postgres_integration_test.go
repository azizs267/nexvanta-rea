package ingestion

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
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"eop.local/s1lab/internal/storage"
	_ "github.com/lib/pq"
)

func testClientCert(t *testing.T)(tls.Certificate,*x509.CertPool) {
	t.Helper()
	k,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil {t.Fatal(e)}
	n:=time.Now()
	ca:=&x509.Certificate{SerialNumber:big.NewInt(1),NotBefore:n.Add(-time.Hour),NotAfter:n.Add(time.Hour),IsCA:true,BasicConstraintsValid:true,KeyUsage:x509.KeyUsageCertSign}
	caDER,e:=x509.CreateCertificate(rand.Reader,ca,ca,&k.PublicKey,k);if e!=nil {t.Fatal(e)}
	parsed,e:=x509.ParseCertificate(caDER);if e!=nil {t.Fatal(e)}
	leafKey,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil {t.Fatal(e)}
	leaf:=&x509.Certificate{SerialNumber:big.NewInt(2),NotBefore:n.Add(-time.Hour),NotAfter:n.Add(time.Hour),KeyUsage:x509.KeyUsageDigitalSignature,ExtKeyUsage:[]x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der,e:=x509.CreateCertificate(rand.Reader,leaf,parsed,&leafKey.PublicKey,k);if e!=nil {t.Fatal(e)}
	pool:=x509.NewCertPool();pool.AddCert(parsed)
	return tls.Certificate{Certificate:[][]byte{der,caDER},PrivateKey:leafKey},pool
}

func TestPostgresMTLSConcurrentReceipts(t *testing.T) {
	dsn:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if dsn=="" {t.Skip("disposable PostgreSQL service not configured")}
	db,e:=sql.Open("postgres",dsn);if e!=nil {t.Fatal("database open failed")}
	defer db.Close()
	db.SetMaxOpenConns(MaxConcurrent)
	ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
	cert,roots:=testClientCert(t)
	fp:=sha256.Sum256(cert.Certificate[0])
	const tenant="00000000-0000-0000-0000-000000000001"
	const device="00000000-0000-0000-0000-000000000003"
	if _,e=db.ExecContext(ctx,"INSERT INTO nexvanta.endpoint_certificate(fingerprint,tenant_id,device_id) VALUES($1,$2,$3)",fp[:],tenant,device);e!=nil {t.Fatal(e)}
	srv:=httptest.NewUnstartedServer(New(storage.PostgresInbox{DB:db}))
	srv.TLS=&tls.Config{MinVersion:tls.VersionTLS13,ClientAuth:tls.RequireAndVerifyClientCert,ClientCAs:roots}
	srv.StartTLS();defer srv.Close()
	tr:=srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.Certificates=[]tls.Certificate{cert}
	c:=&http.Client{Transport:tr,Timeout:5*time.Second}
	defer tr.CloseIdleConnections()
	ts:=time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
	type result struct{code int;id string;err error}
	send:=func(body string)result{
		req,e:=http.NewRequestWithContext(ctx,"POST",srv.URL+"/lab/v2/telemetry",bytes.NewBufferString(body))
		if e!=nil {return result{err:e}}
		req.Header.Set("Content-Type","application/json");req.Header.Set("X-Submission-ID",key);req.Header.Set("X-Telemetry-Stream","performance");req.Header.Set("X-Collected-At",ts)
		resp,e:=c.Do(req);if e!=nil {return result{err:e}}
		defer resp.Body.Close()
		b,e:=io.ReadAll(resp.Body);if e!=nil {return result{err:e}}
		var v struct{ID string `json:"receipt_id"`}
		e=json.Unmarshal(b,&v)
		return result{resp.StatusCode,v.ID,e}
	}
	var wg sync.WaitGroup
	out:=make(chan result,8)
	for i:=0;i<8;i++ {wg.Add(1);go func(){defer wg.Done();out<-send(`{"sample":1}`)}()}
	wg.Wait();close(out)
	created:=0;receipt:=""
	for v:=range out {
		if v.err!=nil || (v.code!=200 && v.code!=201) || v.id=="" {t.Fatal(v)}
		if v.code==201 {created++}
		if receipt=="" {receipt=v.id} else if receipt!=v.id {t.Fatal("receipt mismatch")}
	}
	if created!=1 {t.Fatal(created)}
	if v:=send(`{"sample":2}`);v.code!=409 || v.id!="" {t.Fatal(v)}
	var count int
	if e=db.QueryRowContext(ctx,"SELECT count(*) FROM nexvanta.telemetry_inbox WHERE tenant_id=$1 AND device_id=$2 AND stream='performance' AND submission_id=$3",tenant,device,key).Scan(&count);e!=nil || count!=1 {t.Fatal(e,count)}
	if _,e=db.ExecContext(ctx,"UPDATE nexvanta.endpoint_certificate SET enabled=false WHERE fingerprint=$1",fp[:]);e!=nil {t.Fatal(e)}
	if v:=send(`{"sample":1}`);v.code!=403 || v.id!="" {t.Fatal(v)}
}
