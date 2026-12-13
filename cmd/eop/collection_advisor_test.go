package main

import (
 "bytes"
 "strings"
 "testing"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func TestUnifiedCollectionAdvisor(t *testing.T){
 n:=time.Now().UTC()
 r:=&RestartInvestigationReport{SourceClass:"synthetic",Status:"candidate_review",Boots:[]RestartBootDossier{{At:n,BootRecords:[]uint64{41},Classification:"bugcheck_associated"}},ReviewQueue:[]RestartReviewTask{{Kind:"inspect_stop_code",BootRecords:[]uint64{41},EvidenceRecords:[]uint64{42}}}}
 p:=makeInvestigationPlan(r,nil)
 if p==nil||p.CollectionAdvisor.Status!="review_available"{t.Fatal(p)}
 got:=map[string]bool{}
 for _,item:=range p.CollectionAdvisor.Items{got[item.Kind]=true}
 for _,k:=range []string{"system_marker_time","resource_coverage","application_coverage","crash_metadata"}{if !got[k]{t.Fatal(k,p.CollectionAdvisor)}}
 var b bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&b,UnifiedDiagnosticReport{InvestigationPlan:p});e!=nil||!strings.Contains(b.String(),"Missing evidence and collection advisor")||!strings.Contains(b.String(),"system_marker_time"){t.Fatal(e,b.String())}
 tline:=&UnifiedTemporalReport{SourceClass:"native",TemporalTimeline:restartknowledge.TemporalTimeline{Status:"review_available",ResourceEligible:true,ApplicationEligible:true}}
 p=makeInvestigationPlan(r,tline)
 got=map[string]bool{};for _,item:=range p.CollectionAdvisor.Items{got[item.Kind]=true}
 if !got["resource_coverage"]||!got["application_coverage"]{t.Fatal(p.CollectionAdvisor)}
 r.UnassignedRecords=[]uint64{99}
 p=makeInvestigationPlan(r,nil)
 if p.CollectionAdvisor.Status!="association_unresolved"||len(p.CollectionAdvisor.Items)!=1||p.CollectionAdvisor.Items[0].Kind!="resolve_boot_identity"{t.Fatal(p.CollectionAdvisor)}
 r.SourceClass="stale"
 p=makeInvestigationPlan(r,nil)
 if p.CollectionAdvisor.Status!="system_evidence_unavailable"||len(p.CollectionAdvisor.Items)!=1||p.CollectionAdvisor.Items[0].Kind!="refresh_system"{t.Fatal(p.CollectionAdvisor)}
}
