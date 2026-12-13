package main

import (
 "bytes"
 "encoding/json"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestPeerSignatureKnowledgeReport(t *testing.T){
 n:=time.Now().UTC()
 makeDevice:=func(code uint32,source string)Device{
  id:=uuid();at:=n.Add(-10*time.Minute)
  e:=unclean(2,at);e.Bugcheck=&code
  return Device{ID:id,Reliability:&StoredReliability{ReliabilitySnapshot{id,source,n,[]ReliabilityEvent{boot(1,at),e},false},n}}
 }
 target:=makeDevice(159,sourceFixture)
 peer:=makeDevice(159,sourceFixture)
 task:=restartHistoryFixture(n,"synthetic")
 task.History[2].Finding=&restartknowledge.TechnicianFinding{Kind:"evidence_gap_reported",Source:"synthetic"}
 task.History[3].Outcome="signal_persists"
 peer.MaintenanceTasks=[]MaintenanceTask{task}
 other:=makeDevice(292,sourceFixture)
 foreign:=makeDevice(159,sourceWindows)
 disabled:=makeDevice(159,sourceFixture);disabled.Disabled=true
 stale:=makeDevice(159,sourceFixture);stale.Reliability.Snapshot.CollectedAt=n.Add(-time.Hour)
 s:=State{Devices:map[string]Device{target.ID:target,peer.ID:peer,other.ID:other,foreign.ID:foreign,disabled.ID:disabled,stale.ID:stale}}
 report:=makeEndpointKnowledge(s,target.ID,n)
 r:=report.PeerSignatures
 if r==nil||r.Status!="matching_numeric_codes_observed"||r.Compared!=2||r.Matched!=1||r.Excluded!=3||len(r.Groups)!=1{t.Fatal(r)}
 g:=r.Groups[0]
 if g.Code!=159||g.Peers!=1||g.ReviewedFindingPeers!=1||g.PersistentFindingPeers!=1||g.GapFindingPeers!=1||g.HistoryUnavailablePeers!=0{t.Fatal(g)}
 raw,e:=json.Marshal(r);if e!=nil||strings.Contains(string(raw),peer.ID){t.Fatal(string(raw),e)}
 var b bytes.Buffer
 if e:=endpointKnowledgeTemplate.Execute(&b,report);e!=nil||!strings.Contains(b.String(),"Cross-endpoint numeric stop-code context"){t.Fatal(e)}
 peer.MaintenanceTasks=append(peer.MaintenanceTasks,task);s.Devices[peer.ID]=peer
 r=makePeerSignatureReview(s,target.ID,n)
 if r.Matched!=1||r.Groups[0].ReviewedFindingPeers!=0||r.Groups[0].HistoryUnavailablePeers!=1{t.Fatal(r)}
 target.Reliability.Snapshot.Truncated=true;s.Devices[target.ID]=target
 if r=makePeerSignatureReview(s,target.ID,n);r.Status!="target_evidence_unavailable"{t.Fatal(r)}
 target.Disabled=true;s.Devices[target.ID]=target
 if makeEndpointKnowledge(s,target.ID,n).PeerSignatures!=nil{t.Fatal("disabled endpoint exposed peer context")}
}

func TestPeerSignatureScanLimit(t *testing.T){
 n:=time.Now().UTC();id:=uuid()
 s:=State{Devices:map[string]Device{id:{ID:id}}}
 for len(s.Devices)<=restartknowledge.PeerSignatureLimit{pid:=uuid();s.Devices[pid]=Device{ID:pid}}
 r:=makePeerSignatureReview(s,id,n)
 if r==nil||r.Status!="scan_limit_exceeded"||len(r.Groups)!=0{t.Fatal(r)}
}
