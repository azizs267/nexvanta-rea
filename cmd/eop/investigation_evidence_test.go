package main

import (
 "bytes"
 "strings"
 "testing"
 "time"
)

func TestInvestigationEvidenceReferences(t *testing.T){
 n:=time.Now().UTC()
 r:=&RestartInvestigationReport{SourceClass:"synthetic",Status:"candidate_review",Boots:[]RestartBootDossier{{At:n,BootRecords:[]uint64{41}}},ReviewQueue:[]RestartReviewTask{{Kind:"inspect_stop_code",BootRecords:[]uint64{41},EvidenceRecords:[]uint64{42},Check:"private arbitrary text"}}}
 p:=makeInvestigationPlan(r,nil)
 if p==nil||len(p.Evidence)!=2||p.Evidence[0].Kind!="obtain_missing_evidence"||p.Evidence[0].Total!=1||p.Evidence[1].Kind!="inspect_crash_evidence"||p.Evidence[1].Total!=2{t.Fatal(p)}
 if p.Evidence[0].Quality==nil||p.Evidence[0].Quality.Class!="coverage_gap"||p.Evidence[1].Quality==nil||p.Evidence[1].Quality.Class!="partially_timed_references"||p.Evidence[1].Quality.MissingMarkerTimes!=1{t.Fatal(p.Evidence)}
 refs:=p.Evidence[1].Refs
 if refs[0].BootRecord!=41||refs[0].At==nil||!refs[0].At.Equal(n)||refs[1].Record!=42||refs[1].At!=nil{t.Fatal(refs)}
 var b bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&b,UnifiedDiagnosticReport{InvestigationPlan:p});e!=nil||!strings.Contains(b.String(),"Supporting evidence references")||!strings.Contains(b.String(),"Evidence quality:")||!strings.Contains(b.String(),"partially_timed_references")||strings.Contains(b.String(),"private arbitrary text"){t.Fatal(e,b.String())}
 r.UnassignedRecords=[]uint64{99}
 p=makeInvestigationPlan(r,nil)
 if len(p.Evidence)!=1||p.Evidence[0].Kind!="resolve_association"||p.Evidence[0].Total!=1||p.Evidence[0].Refs[0].Record!=99{t.Fatal(p)}
 if p.Evidence[0].Quality==nil||p.Evidence[0].Quality.Class!="unresolved_identity"{t.Fatal(p.Evidence)}
 r.SourceClass="stale";p=makeInvestigationPlan(r,nil)
 if len(p.Evidence)!=0{t.Fatal(p)}
}
