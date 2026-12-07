package managementqueue

import (
 "bytes"
 "crypto/x509"
 "encoding/pem"
 "errors"
 "net"
 "net/http"
 "sync"
 "time"
)

const platformConnectionLimit=32
const platformExpiryWarning=30*24*time.Hour

type gatewayValidity struct{ start,end time.Time }
func gatewayChainValidity(chain [][]byte)([]gatewayValidity,error){
 var dates []gatewayValidity
 for _,der:=range chain{
  cert,e:=x509.ParseCertificate(der)
  if e!=nil{return nil,errors.New("invalid platform server chain")}
  dates=append(dates,gatewayValidity{cert.NotBefore,cert.NotAfter})
 }
 if len(dates)==0{return nil,errors.New("empty platform server chain")}
 return dates,nil
}
func gatewayClientTrust(raw []byte)(*x509.CertPool,[]gatewayValidity,error){
 pool:=x509.NewCertPool()
 var dates []gatewayValidity
 for len(bytes.TrimSpace(raw))>0{
  block,rest:=pem.Decode(raw)
  if block==nil||block.Type!="CERTIFICATE"{return nil,nil,errors.New("invalid platform client CA")}
  cert,e:=x509.ParseCertificate(block.Bytes)
  if e!=nil||!cert.IsCA||!cert.BasicConstraintsValid{return nil,nil,errors.New("invalid platform client CA")}
  pool.AddCert(cert)
  dates=append(dates,gatewayValidity{cert.NotBefore,cert.NotAfter})
  raw=rest
 }
 if len(dates)==0{return nil,nil,errors.New("empty platform client CA")}
 return pool,dates,nil
}

type GatewayCertificateHealth struct{
 State string
 EarliestExpiry time.Time
 Certificates int
}
func gatewayCertificateHealth(dates []gatewayValidity,now time.Time)GatewayCertificateHealth{
 r:=GatewayCertificateHealth{State:"unknown",Certificates:len(dates)}
 if len(dates)==0||now.IsZero(){return r}
 r.State="valid"
 for _,d:=range dates{
  if r.EarliestExpiry.IsZero()||d.end.Before(r.EarliestExpiry){r.EarliestExpiry=d.end}
  if now.Before(d.start)||!now.Before(d.end){r.State="invalid_time"}
 }
 if r.State=="valid"&&!r.EarliestExpiry.After(now.Add(platformExpiryWarning)){r.State="expiring"}
 return r
}
type gatewayMetrics struct{
 mu sync.Mutex
 active int
 accepted,capacityWaits,served,denied,other uint64
}
func gatewayInc(n *uint64){if *n!=^uint64(0){*n=*n+1}}
type gatewayLimitedListener struct{
 net.Listener
 slots chan struct{}
 done chan struct{}
 once sync.Once
 metrics *gatewayMetrics
}
func newGatewayLimitedListener(l net.Listener,limit int,m *gatewayMetrics)*gatewayLimitedListener{
 return &gatewayLimitedListener{Listener:l,slots:make(chan struct{},limit),done:make(chan struct{}),metrics:m}
}
func(l *gatewayLimitedListener)Accept()(net.Conn,error){
 select{
 case <-l.done:return nil,net.ErrClosed
 case l.slots<-struct{}{}:
 default:
  l.metrics.mu.Lock();gatewayInc(&l.metrics.capacityWaits);l.metrics.mu.Unlock()
  select{case <-l.done:return nil,net.ErrClosed;case l.slots<-struct{}{}:}
 }
 conn,e:=l.Listener.Accept()
 if e!=nil{<-l.slots;return nil,e}
 l.metrics.mu.Lock();l.metrics.active++;gatewayInc(&l.metrics.accepted);l.metrics.mu.Unlock()
 return &gatewayLimitedConn{Conn:conn,release:func(){
  l.metrics.mu.Lock();l.metrics.active--;l.metrics.mu.Unlock()
  <-l.slots
 }},nil
}
func(l *gatewayLimitedListener)Close()error{
 l.once.Do(func(){close(l.done)})
 return l.Listener.Close()
}
type gatewayLimitedConn struct{
 net.Conn
 once sync.Once
 release func()
}
func(c *gatewayLimitedConn)Close()error{
 e:=c.Conn.Close()
 c.once.Do(c.release)
 return e
}

// Only the fixed dashboard handler is wrapped. No optional streaming,
// hijacking or upgrade interfaces are required or exposed.
type gatewayResponseStatus struct{
 http.ResponseWriter
 status int
}
func(w *gatewayResponseStatus)WriteHeader(code int){
 if w.status!=0{return}
 w.status=code
 w.ResponseWriter.WriteHeader(code)
}
func(w *gatewayResponseStatus)Write(p []byte)(int,error){
 if w.status==0{w.WriteHeader(http.StatusOK)}
 return w.ResponseWriter.Write(p)
}
func gatewayCountHandler(h http.Handler,m *gatewayMetrics)http.Handler{
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  wrapped:=&gatewayResponseStatus{ResponseWriter:w}
  h.ServeHTTP(wrapped,r)
  m.mu.Lock();defer m.mu.Unlock()
  switch wrapped.status{
  case http.StatusOK:gatewayInc(&m.served)
  case http.StatusForbidden:gatewayInc(&m.denied)
  default:gatewayInc(&m.other)
  }
 })
}
type PlatformGatewayHealth struct{
 AsOf time.Time
 ConnectionLimit,ActiveConnections int
 AcceptedConnections,CapacityWaits,DashboardResponses,ForbiddenResponses,OtherResponses uint64
 ServerChain,ClientTrust GatewayCertificateHealth
 Limitation string
}
// Health is a trusted local snapshot, not a liveness probe or public route.
// HTTP counters exclude failures before HTTP (including TLS handshakes).
func(g *PlatformGateway)Health()PlatformGatewayHealth{
 if g==nil{return PlatformGatewayHealth{Limitation:"Gateway unavailable."}}
 now:=time.Now().UTC()
 m:=g.metrics
 m.mu.Lock()
 r:=PlatformGatewayHealth{AsOf:now,ConnectionLimit:platformConnectionLimit,ActiveConnections:m.active,
  AcceptedConnections:m.accepted,CapacityWaits:m.capacityWaits,DashboardResponses:m.served,ForbiddenResponses:m.denied,OtherResponses:m.other}
 m.mu.Unlock()
 r.ServerChain=gatewayCertificateHealth(g.serverValidity,now)
 r.ClientTrust=gatewayCertificateHealth(g.clientCAValidity,now)
 r.Limitation="Local process counters only; HTTP outcomes exclude TLS handshake failures. Certificate times cover configured server chain and client trust anchors, not operator leaf inventory, revocation or service availability."
 return r
}
