package managementqueue

import (
 "context"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "database/sql"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"
)

func TestPlatformDashboardAuthorizationAndReadOnly(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC);b.now=func()time.Time{return now}
 b.observe(auditVerificationFailure)
 realNow:=time.Now()
 leaf:=&x509.Certificate{Raw:[]byte("fixture operator certificate"),NotBefore:realNow.Add(-time.Hour),NotAfter:realNow.Add(time.Hour)}
 pins:=[][32]byte{sha256.Sum256(leaf.Raw)}
 handler,e:=NewPlatformDashboardHandler(b,pins);if e!=nil{t.Fatal(e)}
 pins[0]=sha256.Sum256([]byte("replacement"))
 request:=func(method,path string,cert *x509.Certificate,verified bool)*httptest.ResponseRecorder{
  r:=httptest.NewRequest(method,"https://localhost"+path,nil)
  r.Header.Set("X-Platform-Admin","true")
  if cert!=nil{
   r.TLS.PeerCertificates=[]*x509.Certificate{cert}
   if verified{r.TLS.VerifiedChains=[][]*x509.Certificate{{cert}}}
  }
  w:=httptest.NewRecorder();handler.ServeHTTP(w,r);return w
 }
 for _,w:=range []*httptest.ResponseRecorder{request("GET",PlatformDashboardPath,nil,false),request("GET",PlatformDashboardPath,leaf,false),request("GET",PlatformDashboardPath,&x509.Certificate{Raw:[]byte("tenant"),NotBefore:leaf.NotBefore,NotAfter:leaf.NotAfter},true)}{
  if w.Code!=403||strings.Contains(w.Body.String(),"principal_verification_failure"){t.Fatal(w.Code,w.Body.String())}
 }
 if w:=request("POST",PlatformDashboardPath,leaf,true);w.Code!=405{t.Fatal(w.Code)}
 if w:=request("GET",PlatformDashboardPath+"?tenant=1",leaf,true);w.Code!=400{t.Fatal(w.Code)}
 if w:=request("GET",DashboardPath,leaf,true);w.Code!=404{t.Fatal(w.Code)}
 w:=request("GET",PlatformDashboardPath,leaf,true)
 if w.Code!=200||w.Header().Get("Cache-Control")!="no-store"||!strings.Contains(w.Body.String(),"principal_verification_failure")||!strings.Contains(w.Body.String(),"Unavailable"){t.Fatal(w.Code,w.Body.String())}
 if _,s:=b.SessionNoticeQueue();s.Pending!=0{t.Fatal("GET consumed transitions",s)}
 if r:=b.PollSessionAlerts();len(r.Transitions)!=1{t.Fatal(r)}
 w=request("GET",PlatformDashboardPath,leaf,true)
 if w.Code!=200||!strings.Contains(w.Body.String(),"Not acknowledged")||!strings.Contains(w.Body.String(),"Pending 1"){t.Fatal(w.Code,w.Body.String())}
 if _,s:=b.SessionNoticeQueue();s.Pending!=1||s.InFlight!=0{t.Fatal(s)}
}
func TestPlatformCertificateAndConstructor(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 if _,e=NewPlatformDashboardHandler(b,nil);e==nil{t.Fatal("empty allowlist")}
 if _,e=NewPlatformDashboardHandler(b,make([][32]byte,platformPinLimit+1));e==nil{t.Fatal("oversized allowlist")}
 if _,e=NewPlatformDashboardHandler(b,[][32]byte{{}});e==nil{t.Fatal("zero pin")}
 now:=time.Now()
 leaf:=&x509.Certificate{Raw:[]byte("operator"),NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour)}
 pins:=[][32]byte{sha256.Sum256(leaf.Raw)}
 if _,e=NewPlatformDashboardHandler(nil,pins);e==nil{t.Fatal("nil broker")}
 r:=httptest.NewRequest(http.MethodGet,"http://localhost"+PlatformDashboardPath,nil)
 if platformCertificateAllowed(r,pins,now){t.Fatal("no TLS")}
 other:=&x509.Certificate{Raw:[]byte("other")}
 r.TLS=&tls.ConnectionState{PeerCertificates:[]*x509.Certificate{leaf},VerifiedChains:[][]*x509.Certificate{{other}}}
 if platformCertificateAllowed(r,pins,now){t.Fatal("wrong chain leaf")}
 r.TLS.VerifiedChains=[][]*x509.Certificate{{leaf}}
 if !platformCertificateAllowed(r,pins,now)||platformCertificateAllowed(r,pins,leaf.NotAfter){t.Fatal("validity boundary")}
}
