package main

import "testing"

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
