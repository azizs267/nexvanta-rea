package main

import (
 "testing"
 "time"
)

func TestV2MaintenanceFullWindows(t *testing.T){
 at:=time.Now().UTC().Truncate(time.Microsecond)
 id:=uuid()
 baseline:=uuid()
 for _,tc:=range []struct{rule,stream string;elapsed time.Duration;want string}{
  {"EW-RESTART","system",time.Minute,"awaiting_post_action_window"},
  {"EW-APP","application",24*time.Hour,"awaiting_post_action_window"},
  {"EW-APP","application",49*time.Hour,"signal_persists"},
  {"EW-CPU","performance",7*time.Minute,"awaiting_post_action_window"},
  {"EW-CPU","performance",12*time.Minute,"signal_persists"},
 }{
  now:=at.Add(tc.elapsed);d:=earlyWarningFixture(now,id)
  ref:=V2EvidenceReference{Stream:tc.stream,Source:sourceFixture,ReceiptID:uuid(),CollectedAt:now,AcceptedAt:now}
  v:=V2MaintenanceReassessment{Rule:tc.rule,Revision:4,ActionAt:at,ActionGeneration:3,BaselineReceipt:baseline}
  got:=v2MaintenanceOutcome(d,"synthetic",now,makeEarlyWarningReport(d,now),[]V2EvidenceReference{ref},v)
  if got.Outcome!=tc.want || got.BaselineReceipt!=baseline || got.CurrentReceipt!=ref.ReceiptID{t.Fatal(tc.rule,got,tc.want)}
  ref.ReceiptID=baseline
  if got=v2MaintenanceOutcome(d,"synthetic",now,makeEarlyWarningReport(d,now),[]V2EvidenceReference{ref},v);got.Outcome!="awaiting_post_action_evidence"{t.Fatal("baseline reused",got)}
 }
 now:=at.Add(12*time.Minute);d:=earlyWarningFixture(now,id)
 for i:=range d.Performance.Snapshot.Samples{d.Performance.Snapshot.Samples[i].CPU=1000}
 ref:=V2EvidenceReference{Stream:"performance",Source:sourceFixture,ReceiptID:uuid(),CollectedAt:now,AcceptedAt:now}
 v:=V2MaintenanceReassessment{Rule:"EW-CPU",Revision:4,ActionAt:at,ActionGeneration:3,BaselineReceipt:baseline}
 if got:=v2MaintenanceOutcome(d,"synthetic",now,makeEarlyWarningReport(d,now),[]V2EvidenceReference{ref},v);got.Outcome!="no_current_signal_unverified"{t.Fatal("unverified no signal",got)}
 d.Performance.Snapshot.Samples=d.Performance.Snapshot.Samples[len(d.Performance.Snapshot.Samples)-1:]
 if got:=v2MaintenanceOutcome(d,"synthetic",now,makeEarlyWarningReport(d,now),[]V2EvidenceReference{ref},v);got.Outcome!="insufficient_post_action_coverage"{t.Fatal("single sample considered sufficient",got)}
 ref.Source=performanceWindows
 if got:=v2MaintenanceOutcome(d,"synthetic",now,makeEarlyWarningReport(d,now),[]V2EvidenceReference{ref},v);got.Outcome!="evidence_unavailable"{t.Fatal("source mismatch",got)}
}
