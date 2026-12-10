package main

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "path/filepath"
 "testing"
 "time"

 "eop.local/s1lab/internal/diagnosticsession"
 "eop.local/s1lab/internal/deliveryaudit"
)
func caseNoticeFixture(t *testing.T,now time.Time)State{
 t.Helper()
 n:=now.Add(-5*time.Hour)
 l,_,e:=diagnosticsession.Open(diagnosticsession.Ledger{},"persistence",diagnosticsession.Capture{At:n,Status:"answered",Answer:"Unknown.",Limitation:"Test only."});if e!=nil{t.Fatal(e)}
 n=n.Add(time.Second)
 l,_,e=diagnosticsession.AttachCase(l,1,1,diagnosticsession.CaseLink{IncidentID:1,Component:"persistence",IncidentRule:"repeated_failure",IncidentOpenedAt:n.Add(-time.Minute),LinkedAt:n},n);if e!=nil{t.Fatal(e)}
 return State{DiagnosticSessions:l}
}
func TestCaseEscalationDedupAndArchive(t *testing.T){
 now:=time.Now().UTC();original:=caseNoticeFixture(t,now)
 s:=original
 for i:=0;i<3;i++{
  var count int;var e error
  s,count,_,e=queueCaseEscalations(s,now.Add(time.Duration(i)*time.Second));if e!=nil||count!=1{t.Fatal(count,e)}
 }
 if len(s.Notifications)!=3||len(s.DiagnosticSessions.Sessions[0].Case.Notices)!=3||len(original.Notifications)!=0||len(original.DiagnosticSessions.Sessions[0].Case.Notices)!=0{t.Fatal("not atomic copy-on-write")}
 later:=now.Add(5*time.Second)
 s,count,_,e:=queueCaseEscalations(s,later);if e!=nil||count!=0{t.Fatal(count,e)}
 v:=s.DiagnosticSessions.Sessions[0];notice:=v.Case.Notices[0]
 if d:=caseDelivery(s,v,notice,later);d!="pending"{t.Fatal(d)}
 item:=s.Notifications[0]
 item.Status="delivered";item.Attempts=1;item.NextAttempt=time.Time{}
 item.DeliveryAudit,e=deliveryaudit.RecordAttempt(item.DeliveryAudit,0,"delivered","http_200",later);if e!=nil{t.Fatal(e)}
 s.Notifications=append([]Notification{},s.Notifications[1:]...)
 s.DeliveryArchive,e=s.DeliveryArchive.Add(projectDeliveryRecord(item),later);if e!=nil{t.Fatal(e)}
 if d:=caseDelivery(s,v,notice,later);d!="receiver_accepted"{t.Fatal(d)}
 s.DeliveryArchive.Records=nil
 if d:=caseDelivery(s,v,notice,later);d!="not_retained"{t.Fatal(d)}
 _,count,_,e=queueCaseEscalations(s,later.Add(time.Second));if e!=nil||count!=0{t.Fatal("requeued evicted notice",count,e)}
}
func TestCaseEscalationFullAndSaveFailure(t *testing.T){
 now:=time.Now().UTC();s:=caseNoticeFixture(t,now)
 for i:=0;i<notificationLimit;i++{s.Notifications=append(s.Notifications,Notification{ID:fmt.Sprintf("pending-%d",i),Status:"pending"})}
 next,count,blocked,e:=queueCaseEscalations(s,now);if e!=nil||count!=0||!blocked||len(next.DiagnosticSessions.Sessions[0].Case.Notices)!=0||len(next.Notifications)!=notificationLimit{t.Fatal(count,blocked,e)}
 s.Notifications=nil
 store:=&store{dir:filepath.Join(t.TempDir(),"absent"),s:s}
 if e=scanCaseEscalations(store);e==nil{t.Fatal("save should fail")}
 if len(store.s.Notifications)!=0||len(store.s.DiagnosticSessions.Sessions[0].Case.Notices)!=0||store.caseScanStatus!="scan_failed"{t.Fatal("failed persistence mutated state")}
}
func TestCaseEscalationReceiverPayload(t *testing.T){
 now:=time.Now().UTC();s,count,_,e:=queueCaseEscalations(caseNoticeFixture(t,now),now);if e!=nil||count!=1{t.Fatal(count,e)}
 got:=make(chan map[string]any,1)
 server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  var body map[string]any
  if e:=json.NewDecoder(r.Body).Decode(&body);e!=nil{w.WriteHeader(400);return}
  got<-body;w.WriteHeader(200)
 }));defer server.Close()
 client,e:=notificationClient(server.URL+"/notifications");if e!=nil{t.Fatal(e)}
 result:=sendNotification(context.Background(),client,server.URL+"/notifications",s.Notifications[0]);if !result.accepted{t.Fatal(result)}
 select{case body:=<-got:
  if body["scope"]!="diagnostic_case_sla"||body["kind"]!="ownership_overdue"||body["due_at"]==nil||len(body)!=10{t.Fatal(body)}
 default:t.Fatal("missing payload")}
}
