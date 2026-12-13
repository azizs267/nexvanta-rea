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

func TestFleetAcknowledgementPersistence(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n,Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:n,Device:id,Finding:"follow_up_requested"}}}
 s:=State{Devices:map[string]Device{id:{ID:id}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 report:=workspaceReport(s,sel,n)
 if report.Accountability==nil||report.Accountability.Status!="review_available"||len(report.Accountability.Rows)!=1{t.Fatal(report.Accountability)}
 row:=report.Accountability.Rows[0]
 if row.Collection==nil||row.Collection.Status!="system_evidence_unavailable"||len(row.Collection.Items)!=1||row.Collection.Items[0].Kind!="refresh_system"{t.Fatal(row.Collection)}
 in:=restartknowledge.AcknowledgeRequest{ExpectedRevision:0,Device:id,RequestRevision:2,Context:row.Context,EvidenceContext:row.EvidenceContext,Owner:"team-1"}
 next,out,code:=applyFleetAcknowledgement(s,sel,in,n)
 if code!=200||out.Revision!=1||out.Rows[0].Status!="acknowledged"||len(s.ClusterWorkspaces[0].Acknowledgements)!=0{t.Fatal(code,out)}
 if _,_,code=applyFleetAcknowledgement(next,sel,in,n);code!=409{t.Fatal(code)}
 raw,e:=json.Marshal(next);if e!=nil{t.Fatal(e)}
 var restored State
 if json.Unmarshal(raw,&restored)!=nil{t.Fatal("state round trip")}
 report=workspaceReport(restored,sel,n)
 if report.Accountability.Rows[0].Current.Owner!="team-1"{t.Fatal(report)}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Evidence collection recommendations")||!strings.Contains(html.String(),"Escalation acknowledgement and accountability")||!strings.Contains(html.String(),"team-1"){t.Fatal(e,html.String())}
 d:=restored.Devices[id];d.Disabled=true;restored.Devices[id]=d
 in.ExpectedRevision=1;in.Owner="team-2"
 if _,_,code=applyFleetAcknowledgement(restored,sel,in,n);code!=409{t.Fatal(code)}
}

func TestFleetAcknowledgementAuthorization(t *testing.T){
 dir,_,srv,c,_:=lab(t)
 pw,e:=read(dir,"admin-password");if e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{auth,origin bool;body string;status int}{
  {false,false,`{}`,401},
  {true,true,`{}`,403},
  {true,false,`{"expected_revision":0,"device_id":"00000000-0000-0000-0000-000000000001","request_revision":2,"reason_context":"task_or_rule_evidence_gap","reported_owner":"team-1","evidence_context":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`,409},
  {true,false,`{"expected_revision":0,"device_id":"00000000-0000-0000-0000-000000000001","request_revision":2,"reason_context":"task_or_rule_evidence_gap","reported_owner":null}`,400},
 }{
  req,e:=http.NewRequest("POST",srv.URL+"/lab/fleet-workspace/synthetic/159/acknowledgement",strings.NewReader(tc.body));if e!=nil{t.Fatal(e)}
  req.Header.Set("Content-Type","application/json")
  if tc.auth{req.SetBasicAuth("lab-admin",string(pw))}
  if tc.origin{req.Header.Set("Origin","https://example.invalid")}
  resp,e:=c.Do(req);if e!=nil{t.Fatal(e)}
  resp.Body.Close()
  if resp.StatusCode!=tc.status{t.Fatal(tc,resp.StatusCode)}
 }
}

func TestFleetAcknowledgementEvidenceGeneration(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n,Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:n,Device:id,Finding:"follow_up_requested"}}}
 s:=State{Devices:map[string]Device{id:{ID:id}},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 row:=workspaceReport(s,sel,n).Accountability.Rows[0]
 in:=restartknowledge.AcknowledgeRequest{ExpectedRevision:0,Device:id,RequestRevision:2,Context:row.Context,EvidenceContext:row.EvidenceContext,Owner:"team-1"}
 next,_,code:=applyFleetAcknowledgement(s,sel,in,n)
 if code!=200{t.Fatal(code)}
 at:=n.Add(-time.Minute);c:=uint32(159);e:=unclean(2,at);e.Bugcheck=&c
 d:=next.Devices[id];d.Reliability=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,at),e},false},n}
 next.Devices[id]=d
 current:=workspaceReport(next,sel,n).Accountability.Rows[0]
 if current.Status!="review_changed"||current.ChangeReason!="evidence_changed"||current.Context!=row.Context||current.EvidenceContext==row.EvidenceContext{t.Fatal(current)}
 if current.Delta==nil||current.Delta.Status!="changes_observed"||len(current.Delta.Changes)!=1||current.Delta.Changes[0].Kind!="system_snapshot"||current.Delta.Changes[0].Before!="unavailable"||current.Delta.Changes[0].After!="eligible"{t.Fatal(current.Delta)}
 if current.Collection==nil||current.Collection.Status!="no_additional_requests"||len(current.Collection.Items)!=0{t.Fatal(current.Collection)}
 if current.Triage==nil||current.Triage.Primary!="evidence_availability_change"||current.Triage.Status!="review_available"{t.Fatal(current.Triage)}
 var rendered bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&rendered,workspaceReport(next,sel,n));e!=nil||!strings.Contains(rendered.String(),"Diagnostic change triage")||!strings.Contains(rendered.String(),"Diagnostic evidence delta")||!strings.Contains(rendered.String(),"system_snapshot"){t.Fatal(e,rendered.String())}
 in.ExpectedRevision=1
 if _,_,code=applyFleetAcknowledgement(next,sel,in,n);code!=409{t.Fatal(code)}
 in.EvidenceContext=current.EvidenceContext
 renewed,out,code:=applyFleetAcknowledgement(next,sel,in,n)
 if code!=200||out.Rows[0].Status!="acknowledged"||len(renewed.ClusterWorkspaces[0].Acknowledgements)!=2{t.Fatal(code,out)}
}
