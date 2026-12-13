package main

import (
 "bytes"
 "encoding/json"
 "net/http"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestFleetCollectionTrackingPersistence(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n,Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:n,Device:id,Finding:"follow_up_requested"}}}
 s:=State{Devices:map[string]Device{id:{ID:id}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 row:=workspaceReport(s,sel,n).Accountability.Rows[0]
 in:=restartknowledge.CollectionRequest{ExpectedRevision:0,Action:"request",Device:id,RequestRevision:2,Kind:"refresh_system",EvidenceContext:row.EvidenceContext}
 next,out,code:=applyFleetCollectionTracking(s,sel,in,n)
 if code!=200||out.Requested!=1||len(s.ClusterWorkspaces[0].CollectionHistory)!=0{t.Fatal(code,out)}
 if _,_,code=applyFleetCollectionTracking(next,sel,in,n);code!=409{t.Fatal(code)}
 at:=n.Add(-time.Minute);c:=uint32(159);e:=unclean(2,at);e.Bugcheck=&c
 d:=next.Devices[id];d.Reliability=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,at),e},false},n}
 next.Devices[id]=d
 out=workspaceReport(next,sel,n).CollectionTracking
 if out.Requested!=1||!out.Items[0].SystemSnapshotAvailable||!out.Items[0].EvidenceChanged{t.Fatal(out)}
 in.ExpectedRevision=1;in.Action="report_received";in.CollectionID=1
 next,out,code=applyFleetCollectionTracking(next,sel,in,n)
 if code!=200||out.Received!=1{t.Fatal(code,out)}
 raw,e2:=json.Marshal(next);if e2!=nil{t.Fatal(e2)}
 var restored State
 if json.Unmarshal(raw,&restored)!=nil{t.Fatal("state round trip")}
 report:=workspaceReport(restored,sel,n)
 if report.CollectionTracking.Received!=1{t.Fatal(report.CollectionTracking)}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Evidence collection tracking")||!strings.Contains(html.String(),"receipt_reported"){t.Fatal(e,html.String())}
 d=restored.Devices[id];d.Disabled=true;restored.Devices[id]=d
 in.ExpectedRevision=2;in.Action="report_reviewed"
 if _,_,code=applyFleetCollectionTracking(restored,sel,in,n);code!=409{t.Fatal(code)}
}

func TestFleetCollectionTrackingAuthorization(t *testing.T){
 dir,_,srv,c,_:=lab(t)
 pw,e:=read(dir,"admin-password");if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{auth,origin bool;body string;status int}{
  {false,false,`{}`,401},
  {true,true,`{}`,403},
  {true,false,`{"expected_revision":0,"action":"request","collection_id":0,"device_id":"00000000-0000-0000-0000-000000000001","request_revision":2,"kind":"refresh_system","evidence_context":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`,409},
 }{
  req,e:=http.NewRequest("POST",srv.URL+"/lab/fleet-workspace/synthetic/159/collection",strings.NewReader(tc.body));if e!=nil{t.Fatal(e)}
  req.Header.Set("Content-Type","application/json")
  if tc.auth{req.SetBasicAuth("lab-admin",string(pw))}
  if tc.origin{req.Header.Set("Origin","https://example.invalid")}
  resp,e:=c.Do(req);if e!=nil{t.Fatal(e)}
  resp.Body.Close()
  if resp.StatusCode!=tc.status{t.Fatal(tc,resp.StatusCode)}
 }
}
