package managementqueue

import (
 "context"
 "crypto/tls"
 "errors"
 "net"
 "net/http"
 "time"
)

// PlatformGateway is an explicitly started, loopback-only lab listener.
// It is not attached to the tenant HTTP server or enabled by default.
type PlatformGateway struct {
 listener net.Listener
 server *http.Server
 metrics *gatewayMetrics
 serverValidity,clientCAValidity []gatewayValidity
}

// NewPlatformGateway binds an ephemeral IPv4 loopback port. Call Serve
// exactly once and Close on every exit. All credentials must come from
// trusted configuration; no client-supplied CA, key, or allowlist.
func NewPlatformGateway(b *SessionBroker,certPEM,keyPEM,clientCAPEM []byte,pins [][32]byte)(*PlatformGateway,error){
 handler,e:=NewPlatformDashboardHandler(b,pins)
 if e!=nil{return nil,e}
 if len(certPEM)==0||len(certPEM)>64*1024||len(keyPEM)==0||len(keyPEM)>64*1024||len(clientCAPEM)==0||len(clientCAPEM)>64*1024{return nil,errors.New("invalid platform TLS material")}
 cert,e:=tls.X509KeyPair(certPEM,keyPEM)
 if e!=nil{return nil,errors.New("invalid platform server key pair")}
 serverValidity,e:=gatewayChainValidity(cert.Certificate)
 if e!=nil{return nil,e}
 pool,clientCAValidity,e:=gatewayClientTrust(clientCAPEM)
 if e!=nil{return nil,e}
 config:=&tls.Config{
  Certificates:[]tls.Certificate{cert},
  ClientCAs:pool,ClientAuth:tls.RequireAndVerifyClientCert,
  MinVersion:tls.VersionTLS13,SessionTicketsDisabled:true,
  NextProtos:[]string{"http/1.1"},
 }
 listener,e:=net.Listen("tcp4","127.0.0.1:0")
 if e!=nil{return nil,e}
 metrics:=&gatewayMetrics{}
 limited:=newGatewayLimitedListener(listener,platformConnectionLimit,metrics)
 server:=&http.Server{
  Handler:gatewayCountHandler(handler,metrics),TLSConfig:config,
  TLSNextProto:map[string]func(*http.Server,*tls.Conn,http.Handler){},
  ReadHeaderTimeout:3*time.Second,ReadTimeout:5*time.Second,
  WriteTimeout:5*time.Second,IdleTimeout:15*time.Second,MaxHeaderBytes:16*1024,
 }
 return &PlatformGateway{listener:limited,server:server,metrics:metrics,serverValidity:serverValidity,clientCAValidity:clientCAValidity},nil
}
func(g *PlatformGateway)Addr()string{return g.listener.Addr().String()}
func(g *PlatformGateway)Serve()error{return g.server.ServeTLS(g.listener,"","")}
func(g *PlatformGateway)Shutdown(ctx context.Context)error{return g.server.Shutdown(ctx)}
func(g *PlatformGateway)Close(){
 _=g.server.Close()
 _=g.listener.Close()
}
