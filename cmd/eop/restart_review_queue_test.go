package main

import (
 "testing"
 "reflect"
 "bytes"
 "strings"
 "time"
)

func TestRestartReviewQueue(t *testing.T) {
 r:=&RestartInvestigationReport{
  Boots:[]RestartBootDossier{
   {Classification:"unclean_associated",BootRecords:[]uint64{1},UncleanRecords:[]uint64{2},NextCheck:"inspect power evidence"},
   {Classification:"bugcheck_associated",SignatureStatus:"multiple_reported_codes_unresolved",BootRecords:[]uint64{3},BugcheckRecords:[]uint64{4,5}},
   {Classification:"bugcheck_associated",SignatureStatus:"single_reported_code",BootRecords:[]uint64{6},Signatures:[]RestartSignatureReview{{Code:0x9f,RecordIDs:[]uint64{7},NextCheck:"inspect dump"}}},
  },
  RepeatedSignatures:[]RestartSignaturePattern{{Code:0x9f,BootRecords:[]uint64{6,8},NextCheck:"compare dumps"}},
 }
 q:=buildRestartReviewQueue(r)
 if len(q)!=4||q[0].Kind!="resolve_conflict"||q[1].Kind!="compare_repeated_signature"||q[2].Kind!="inspect_unclean_shutdown"||q[3].Kind!="inspect_stop_code"||q[3].EvidenceRecords[0]!=7{t.Fatal(q)}
 r.UnassignedRecords=[]uint64{99}
 q=buildRestartReviewQueue(r)
 if len(q)!=1||q[0].Kind!="resolve_association"||q[0].EvidenceRecords[0]!=99{t.Fatal(q)}
 r.UnassignedRecords=nil
 r.RepeatedSignatures=nil
 r.Boots=nil
 for i:=0;i<40;i++{r.Boots=append(r.Boots,RestartBootDossier{Classification:"restart_intent_observed"})}
 if q=buildRestartReviewQueue(r);len(q)!=32{t.Fatal(len(q))}
 if q=buildRestartReviewQueue(nil);len(q)!=0{t.Fatal(q)}
}

func TestRestartReviewEvidenceReferences(t *testing.T) {
 r:=&RestartInvestigationReport{
  Boots:[]RestartBootDossier{
   {Classification:"conflicting_restart_evidence",BootRecords:[]uint64{9,8,9},UncleanRecords:[]uint64{12,0},BugcheckRecords:[]uint64{13,12},InitiatedRecords:[]uint64{11}},
   {Classification:"bugcheck_associated",SignatureStatus:"single_reported_code",BootRecords:[]uint64{1},Signatures:[]RestartSignatureReview{{Code:159,RecordIDs:[]uint64{4,3,4}}}},
   {Classification:"bugcheck_associated",SignatureStatus:"single_reported_code",BootRecords:[]uint64{2},Signatures:[]RestartSignatureReview{{Code:159,RecordIDs:[]uint64{5}}}},
   {Classification:"bugcheck_associated",SignatureStatus:"single_reported_code",BootRecords:[]uint64{6},Signatures:[]RestartSignatureReview{{Code:159,RecordIDs:[]uint64{7}}}},
  },
  RepeatedSignatures:[]RestartSignaturePattern{{Code:159,BootRecords:[]uint64{2,1}}},
 }
 q:=buildRestartReviewQueue(r)
 if !reflect.DeepEqual(q[0].BootRecords,[]uint64{8,9})||!reflect.DeepEqual(q[0].EvidenceRecords,[]uint64{11,12,13}){t.Fatal(q[0])}
 if !reflect.DeepEqual(q[1].BootRecords,[]uint64{1,2})||!reflect.DeepEqual(q[1].EvidenceRecords,[]uint64{3,4,5}){t.Fatal(q[1])}
 if !reflect.DeepEqual(r.Boots[0].BootRecords,[]uint64{9,8,9}){t.Fatal("mutated dossier")}
}
func TestRestartReviewQueueIntegrated(t *testing.T) {
 n:=time.Now().UTC()
 id:=uuid()
 at:=n.Add(-10*time.Minute)
 code:=uint32(159)
 m:=unclean(2,at);m.Bugcheck=&code
 s:=&StoredReliability{ReliabilitySnapshot{id,sourceFixture,n,[]ReliabilityEvent{boot(1,at),m},false},n}
 d:=Device{ID:id,Reliability:s}
 u:=makeUnifiedDiagnostics(d,n)
 r:=u.RestartInvestigation
 if r==nil||r.ReviewQueueTotal!=1||r.ReviewQueueTruncated||len(r.ReviewQueue)!=1||r.ReviewQueue[0].Kind!="inspect_stop_code"{t.Fatal(r)}
 var out bytes.Buffer
 if err:=unifiedDiagnosticTemplate.Execute(&out,u);err!=nil||!strings.Contains(out.String(),"Total eligible checks: 1")||!strings.Contains(out.String(),"inspect_stop_code"){t.Fatal(err,out.String())}
 s.Snapshot.Truncated=true
 r=makeUnifiedDiagnostics(d,n).RestartInvestigation
 if r==nil||r.ReviewQueueTotal!=0||len(r.ReviewQueue)!=0||r.ReviewQueueTruncated{t.Fatal(r)}
}
