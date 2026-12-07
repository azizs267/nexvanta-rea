package managementqueue

import (
 "context"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "database/sql"
 "net"
 "net/http"
 "testing"
 "time"
)

func TestGatewayConnectionBound(t *testing.T){
 raw,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{t.Fatal(e)}
 m:=&gatewayMetrics{}
 l:=newGatewayLimitedListener(raw,1,m);defer l.Close()
 dial:=func()net.Conn{c,e:=net.DialTimeout("tcp4",raw.Addr().String(),time.Second);if e!=nil{t.Fatal(e)};t.Cleanup(func(){c.Close()});return c}
 dial()
 first,e:=l.Accept();if e!=nil{t.Fatal(e)};defer first.Close()
 dial()
 type outcome struct{c net.Conn;e error}
 next:=make(chan outcome,1)
 go func(){c,e:=l.Accept();next<-outcome{c,e}}()
 deadline:=time.After(3*time.Second)
 for{
  m.mu.Lock();waiting:=m.capacityWaits;m.mu.Unlock()
  if waiting==1{break}
  select{case <-deadline:t.Fatal("accept did not reach capacity wait");case <-time.After(time.Millisecond):}
 }
 select{case x:=<-next:if x.c!=nil{x.c.Close()};t.Fatal("accepted past limit",x.e);default:}
 first.Close();first.Close()
 var second net.Conn
 select{case x:=<-next:if x.e!=nil{t.Fatal(x.e)};second=x.c;case <-time.After(3*time.Second):t.Fatal("slot not released")}
 defer second.Close()
 m.mu.Lock();active,accepted,waits:=m.active,m.accepted,m.capacityWaits;m.mu.Unlock()
 if active!=1||accepted!=2||waits!=1{t.Fatal(active,accepted,waits)}
 go func(){c,e:=l.Accept();next<-outcome{c,e}}()
 l.Close()
 select{case x:=<-next:if x.c!=nil{x.c.Close()};if x.e==nil{t.Fatal("accept after close")};case <-time.After(3*time.Second):t.Fatal("close did not unblock")}
 second.Close()
 m.mu.Lock();active=m.active;m.mu.Unlock()
 if active!=0{t.Fatal(active)}
}
func TestGatewayCertificateTimeHealth(t *testing.T){
 now:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 d:=[]gatewayValidity{{now.Add(-time.Hour),now.Add(31*24*time.Hour)},{now.Add(-time.Hour),now.Add(platformExpiryWarning)}}
 if r:=gatewayCertificateHealth(d,now);r.State!="expiring"||!r.EarliestExpiry.Equal(d[1].end){t.Fatal(r)}
 d[1].end=now
 if r:=gatewayCertificateHealth(d,now);r.State!="invalid_time"{t.Fatal(r)}
 d[1].end=now.Add(40*24*time.Hour);d[1].start=now.Add(time.Second)
 if r:=gatewayCertificateHealth(d,now);r.State!="invalid_time"{t.Fatal(r)}
 d[1].start=now
 if r:=gatewayCertificateHealth(d,now);r.State!="valid"{t.Fatal(r)}
 if r:=gatewayCertificateHealth(nil,now);r.State!="unknown"{t.Fatal(r)}
}
func TestGatewayHealthHTTPOutcomes(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 ca:=gatewayCert(t,"CA",1,nil,0)
 server:=gatewayCert(t,"server",2,&ca,x509.ExtKeyUsageServerAuth)
 admin:=gatewayCert(t,"admin",3,&ca,x509.ExtKeyUsageClientAuth)
 other:=gatewayCert(t,"other",4,&ca,x509.ExtKeyUsageClientAuth)
 pins:=[][32]byte{sha256.Sum256(admin.cert.Raw)}
 if bad,e:=NewPlatformGateway(b,server.certPEM,server.keyPEM,admin.certPEM,pins);e==nil{bad.Close();t.Fatal("non-CA trust accepted")}
 g,e:=NewPlatformGateway(b,server.certPEM,server.keyPEM,ca.certPEM,pins);if e!=nil{t.Fatal(e)}
 defer g.Close()
 done:=make(chan error,1);go func(){done<-g.Serve()}()
 get:=func(c *http.Client,path string,want int){
  resp,e:=c.Get("https://"+g.Addr()+path);if e!=nil{t.Fatal(e)}
  resp.Body.Close()
  if resp.StatusCode!=want{t.Fatal(resp.StatusCode)}
 }
 good:=gatewayClient(t,ca,&admin,tls.VersionTLS13)
 get(good,PlatformDashboardPath,200)
 get(gatewayClient(t,ca,&other,tls.VersionTLS13),PlatformDashboardPath,403)
 get(good,DashboardPath,404)
 // Counters are updated when the handler returns; shutdown synchronizes.
 ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
 if e=g.Shutdown(ctx);e!=nil{t.Fatal(e)}
 <-done
 h:=g.Health()
 if h.ConnectionLimit!=32||h.AcceptedConnections!=3||h.DashboardResponses!=1||h.ForbiddenResponses!=1||h.OtherResponses!=1||h.ServerChain.State!="expiring"||h.ClientTrust.State!="expiring"{t.Fatal(h)}
}
