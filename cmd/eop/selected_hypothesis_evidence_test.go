package main

import (
 "testing"
 "time"
)

func TestSelectedHypothesisWorkspaceEvidence(t *testing.T){
 n:=time.Now().UTC();id:=uuid();b:=n.Add(-10*time.Minute);code:=uint32(159)
 e:=unclean(2,b);e.Bugcheck=&code
 snapshot:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,b),e},false},n}
 s:=State{Devices:map[string]Device{id:{ID:id,Reliability:snapshot}}}
 r:=makeSelectedHypothesisEvidence(s,id,"synthetic",159,n)
 if r.Status!="selected_code_references_available"||len(r.Boots)!=1||r.Boots[0].BootRecord!=1||len(r.Boots[0].Markers)!=1||r.Boots[0].Markers[0]!=2{t.Fatal(r)}
 r=makeSelectedHypothesisEvidence(s,id,"synthetic",292,n)
 if r.Status!="selected_code_not_observed_unverified"||len(r.Boots)!=0{t.Fatal(r)}
 r=makeSelectedHypothesisEvidence(s,id,"native",159,n)
 if r.Status!="eligible_same_source_snapshot_unavailable"||len(r.Boots)!=0{t.Fatal(r)}
 d:=s.Devices[id];d.Disabled=true;s.Devices[id]=d
 r=makeSelectedHypothesisEvidence(s,id,"synthetic",159,n)
 if r.Status!="endpoint_unavailable"{t.Fatal(r)}
}
