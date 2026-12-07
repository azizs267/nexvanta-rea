package managementqueue

import (
 "context"
 "crypto/ecdsa"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "crypto/x509/pkix"
 "database/sql"
 "encoding/pem"
 "errors"
 "io"
 "math/big"
 "net"
 "net/http"
 "strings"
 "testing"
 "time"
)

type gatewayFixtureCert struct{
 cert *x509.Certificate
 key *ecdsa.PrivateKey
 certPEM,keyPEM []byte
}
func gatewayCert(t *testing.T,name string,serial int64,parent *gatewayFixtureCert,usage x509.ExtKeyUsage)gatewayFixtureCert{
 t.Helper()
 key,e:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if e!=nil{t.Fatal(e)}
 now:=time.Now()
 tmpl:=&x509.Certificate{SerialNumber:big.NewInt(serial),Subject:pkix.Name{CommonName:name},NotBefore:now.Add(-time.Hour),NotAfter:now.Add(time.Hour),BasicConstraintsValid:true,KeyUsage:x509.KeyUsageDigitalSignature}
 issuer,signer:=tmpl,key
 if parent==nil{tmpl.IsCA=true;tmpl.KeyUsage|=x509.KeyUsageCertSign}else{
  issuer,signer=parent.cert,parent.key
  tmpl.ExtKeyUsage=[]x509.ExtKeyUsage{usage}
  if usage==x509.ExtKeyUsageServerAuth{tmpl.IPAddresses=[]net.IP{net.ParseIP("127.0.0.1")}}
 }
 der,e:=x509.CreateCertificate(rand.Reader,tmpl,issuer,&key.PublicKey,signer);if e!=nil{t.Fatal(e)}
 parsed,e:=x509.ParseCertificate(der);if e!=nil{t.Fatal(e)}
 raw,e:=x509.MarshalECPrivateKey(key);if e!=nil{t.Fatal(e)}
 return gatewayFixtureCert{parsed,key,pem.EncodeToMemory(&pem.Block{Type:"CERTIFICATE",Bytes:der}),pem.EncodeToMemory(&pem.Block{Type:"EC PRIVATE KEY",Bytes:raw})}
}
func gatewayClient(t *testing.T,root gatewayFixtureCert,cert *gatewayFixtureCert,maxVersion uint16)*http.Client{
 t.Helper()
 roots:=x509.NewCertPool();roots.AddCert(root.cert)
 cfg:=&tls.Config{RootCAs:roots,MinVersion:tls.VersionTLS12,MaxVersion:maxVersion}
 if cert!=nil{
  pair,e:=tls.X509KeyPair(cert.certPEM,cert.keyPEM);if e!=nil{t.Fatal(e)}
  // Force presentation so wrong-CA and wrong-EKU paths are exercised.
  cfg.GetClientCertificate=func(*tls.CertificateRequestInfo)(*tls.Certificate,error){return &pair,nil}
 }
 tr:=&http.Transport{TLSClientConfig:cfg,DisableKeepAlives:true}
 t.Cleanup(tr.CloseIdleConnections)
 return &http.Client{Transport:tr,Timeout:5*time.Second}
}
func TestPlatformGatewayRealMTLS(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.observe(auditVerificationFailure)
 platformCA:=gatewayCert(t,"platform CA",1,nil,0)
 tenantCA:=gatewayCert(t,"tenant CA",2,nil,0)
 serverCA:=gatewayCert(t,"server CA",3,nil,0)
 server:=gatewayCert(t,"server",4,&serverCA,x509.ExtKeyUsageServerAuth)
 admin:=gatewayCert(t,"administrator",5,&platformCA,x509.ExtKeyUsageClientAuth)
 unpinned:=gatewayCert(t,"unpinned",6,&platformCA,x509.ExtKeyUsageClientAuth)
 tenant:=gatewayCert(t,"tenant",7,&tenantCA,x509.ExtKeyUsageClientAuth)
 wrongEKU:=gatewayCert(t,"wrong usage",8,&platformCA,x509.ExtKeyUsageServerAuth)
 pins:=[][32]byte{sha256.Sum256(admin.cert.Raw),sha256.Sum256(tenant.cert.Raw),sha256.Sum256(wrongEKU.cert.Raw)}
 g,e:=NewPlatformGateway(b,server.certPEM,server.keyPEM,platformCA.certPEM,pins);if e!=nil{t.Fatal(e)}
 defer g.Close()
 done:=make(chan error,1);go func(){done<-g.Serve()}()
 host,_,e:=net.SplitHostPort(g.Addr());if e!=nil||host!="127.0.0.1"{t.Fatal(g.Addr(),e)}
 url:="https://"+g.Addr()
 get:=func(c *http.Client,path string)(int,string,error){
  resp,e:=c.Get(url+path);if e!=nil{return 0,"",e}
  defer resp.Body.Close()
  data,e:=io.ReadAll(io.LimitReader(resp.Body,128*1024+1))
  return resp.StatusCode,string(data),e
 }
 good:=gatewayClient(t,serverCA,&admin,tls.VersionTLS13)
 status,body,e:=get(good,PlatformDashboardPath)
 if e!=nil||status!=200||!strings.Contains(body,"principal_verification_failure"){t.Fatal(status,e,body)}
 status,body,e=get(gatewayClient(t,serverCA,&unpinned,tls.VersionTLS13),PlatformDashboardPath)
 if e!=nil||status!=403||strings.Contains(body,"principal_verification_failure"){t.Fatal(status,e,body)}
 for _,c:=range []*http.Client{
  gatewayClient(t,serverCA,nil,tls.VersionTLS13),
  gatewayClient(t,serverCA,&tenant,tls.VersionTLS13),
  gatewayClient(t,serverCA,&wrongEKU,tls.VersionTLS13),
  gatewayClient(t,tenantCA,&admin,tls.VersionTLS13),
  gatewayClient(t,serverCA,&admin,tls.VersionTLS12),
 }{
  if status,_,e=get(c,PlatformDashboardPath);e==nil{t.Fatal("unexpected handshake success",status)}
 }
 if status,_,e=get(good,DashboardPath);e!=nil||status!=404{t.Fatal(status,e)}
 if _,s:=b.SessionNoticeQueue();s.Pending!=0{t.Fatal("read consumed transitions",s)}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 if e=g.Shutdown(ctx);e!=nil{t.Fatal(e)}
 select{case e=<-done:if !errors.Is(e,http.ErrServerClosed){t.Fatal(e)};case <-ctx.Done():t.Fatal("server did not stop")}
}
func TestPlatformGatewayInvalidConfiguration(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 ca:=gatewayCert(t,"CA",1,nil,0)
 server:=gatewayCert(t,"server",2,&ca,x509.ExtKeyUsageServerAuth)
 pins:=[][32]byte{sha256.Sum256(server.cert.Raw)}
 for _,x:=range []struct{cert,key,ca []byte; pins [][32]byte}{
  {server.certPEM,server.keyPEM,[]byte("invalid"),pins},
  {server.certPEM,ca.keyPEM,ca.certPEM,pins},
  {server.certPEM,server.keyPEM,ca.certPEM,nil},
 }{
  if g,e:=NewPlatformGateway(b,x.cert,x.key,x.ca,x.pins);e==nil{g.Close();t.Fatal("invalid configuration accepted")}
 }
}
