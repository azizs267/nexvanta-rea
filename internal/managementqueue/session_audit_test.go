package managementqueue

import (
 "context"
 "database/sql"
 "net/http"
 "sync"
 "testing"
 "time"
)

func TestSessionAuditSignalsAndWindow(t *testing.T){
 p:=Principal{Tenant:dev(1),Login:"nx_test_manager",Role:"manager",OID:42}
 actual:=p
 fail:=false
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){
  if fail{return nil,nil,errSession}
  db:=sql.OpenDB(bindingConnector{connector{&fixture{}},actual,true})
  return db,func(){db.Close()},nil
 });if e!=nil{t.Fatal(e)}
 now:=time.Date(2026,12,6,1,1,0,0,time.UTC)
 b.now=func()time.Time{return now}
 c,e:=b.Issue(p);if e!=nil{t.Fatal(e)}
 deny:=func(cookie *http.Cookie){t.Helper();if _,_,e:=b.Resolve(context.Background(),sessionRequest(cookie));e==nil{t.Fatal("unexpected admission")}}
 for i:=0;i<10;i++{deny(&http.Cookie{Name:SessionCookie,Value:"invalid"})}
 fail=true
 for i:=0;i<3;i++{deny(c)}
 fail=false;actual.Tenant=dev(2);deny(c);actual=p
 var leases []func()
 for i:=0;i<sessionParallel;i++{
  _,release,e:=b.Resolve(context.Background(),sessionRequest(c));if e!=nil{t.Fatal(e)}
  leases=append(leases,release);t.Cleanup(release)
 }
 for i:=0;i<3;i++{deny(c)}
 for _,release:=range leases{release()}
 if !b.Revoke(c.Value){t.Fatal("revoke")}
 deny(c)
 x:=b.AuditSnapshot()
 if x.Issued!=1||x.Revoked!=1||x.RequestDenied!=10||x.UnknownSession!=1||x.ProviderFailure!=3||x.VerificationFailure!=1||x.Pressure!=3||x.Admitted!=uint64(sessionParallel){t.Fatalf("unexpected counts: %+v",x)}
 if !x.RepeatedDenials||!x.ResourcePressure||!x.ProviderUnhealthy||!x.VerificationWarning||x.ClockRegression{t.Fatalf("unexpected warnings: %+v",x)}
 now=now.Add(-time.Minute)
 if x=b.AuditSnapshot();!x.ClockRegression||x.RequestDenied!=10{t.Fatal("rollback discarded evidence")}
 now=time.Date(2026,12,6,1,5,0,0,time.UTC)
 if x=b.AuditSnapshot();x.RequestDenied!=0||x.RepeatedDenials||x.ResourcePressure||x.ClockRegression||!x.WindowStart.Equal(now){t.Fatalf("window did not rotate: %+v",x)}
}
func TestSessionAuditConcurrentAndSaturated(t *testing.T){
 b,e:=NewSessionBroker(func(context.Context,Principal)(*sql.DB,func(),error){return nil,nil,errSession});if e!=nil{t.Fatal(e)}
 b.now=func()time.Time{return time.Date(2026,12,6,1,0,0,0,time.UTC)}
 var wg sync.WaitGroup
 for i:=0;i<64;i++{wg.Add(1);go func(){defer wg.Done();b.observe(auditRequestDenied);_ = b.AuditSnapshot()}()}
 wg.Wait()
 if x:=b.AuditSnapshot();x.RequestDenied!=64{t.Fatal("lost counts",x)}
 b.audit.mu.Lock();b.audit.counts[auditRequestDenied]=^uint64(0);b.audit.mu.Unlock()
 b.observe(auditRequestDenied)
 if x:=b.AuditSnapshot();x.RequestDenied!=^uint64(0)||!x.RepeatedDenials{t.Fatal("counter wrapped",x)}
}
