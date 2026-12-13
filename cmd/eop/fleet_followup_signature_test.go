package main

import (
 "bytes"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestWorkspaceSelectedSignatureReview(t *testing.T){
 n:=time.Now().UTC();id:=uuid();task:=restartHistoryFixture(n,"synthetic")
 action:=task.History[2].At
 task.History[2].RestartBaseline=&RestartActionBaseline{SourceClass:"synthetic",CollectedAt:action,ReceivedAt:action,Signatures:[]RestartBaselineSignature{{Code:159,BootRecord:10,EvidenceRecords:[]uint64{11}}}}
 w:=restartknowledge.ClusterWorkspace{Source:"synthetic",Code:159,OpenedAt:n.Add(-90*time.Hour),Revision:2,Reviews:[]restartknowledge.WorkspaceReview{{Revision:2,At:n.Add(-80*time.Hour),Device:id,Finding:"follow_up_requested"}}}
 at:=n.Add(-10*time.Minute);code:=uint32(159);e:=unclean(2,at);e.Bugcheck=&code
 d:=Device{ID:id,MaintenanceTasks:[]MaintenanceTask{task},Reliability:&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,at),e},false},n}}
 s:=State{Devices:map[string]Device{id:d},ClusterWorkspaces:[]restartknowledge.ClusterWorkspace{w}}
 sel,_:=restartknowledge.ParseClusterSelector("synthetic","159","")
 report:=workspaceReport(s,sel,n)
 v:=report.Followups.Rows[0].SignatureReview
 if v==nil||v.Status!="later_cluster_code_observed"||v.MatchingObservations!=1{t.Fatal(v)}
 var html bytes.Buffer
 if e:=fleetWorkspaceTemplate.Execute(&html,report);e!=nil||!strings.Contains(html.String(),"Selected cluster signature review")||!strings.Contains(html.String(),"later_cluster_code_observed"){t.Fatal(e,html.String())}
 d.Reliability.Snapshot.Source=sourceWindows;s.Devices[id]=d
 v=workspaceReport(s,sel,n).Followups.Rows[0].SignatureReview
 if v==nil||v.Status!="later_evidence_unavailable"{t.Fatal(v)}
 d.Reliability.Snapshot.Source=sourceFixture;s.Devices[id]=d
 w.Reviews[0].At=n.Add(-2*time.Hour);s.ClusterWorkspaces[0]=w
 if v=workspaceReport(s,sel,n).Followups.Rows[0].SignatureReview;v!=nil{t.Fatal(v)}
}
