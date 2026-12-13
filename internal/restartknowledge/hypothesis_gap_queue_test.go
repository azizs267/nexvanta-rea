package restartknowledge

import (
 "encoding/json"
 "fmt"
 "testing"
 "time"
)

func TestHypothesisGapReviewQueue(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC)
 makeReport:=func(source string,code uint32)HypothesisConfirmationReport{
  in:=HypothesisContextInput{Source:source,Resolved:true,Boots:[]HypothesisBoot{{1,code},{2,code}},Patterns:[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,2}},{"prior_sustained_ram",[]uint64{1,2}}},Maintenance:[]HypothesisMaintenance{{3,[]uint64{2}},{6,[]uint64{2}}}}
  e:=ReviewSelectedHypothesisEvidence(in,code,[]SelectedBootEvidence{{1,n,[]uint64{11},nil},{2,n,[]uint64{12},nil}},n,n,n)
  return ReviewHypothesisConfirmation(e,[]ConfirmationCollection{{Kind:"system_marker_time",Status:"supported_for_bounded_review",Stage:"receipt_reported",ID:1,CollectedAt:&n,ReceivedAt:&n,Code:code,MatchingBoots:2,ValidationStatus:"selected_code_references_available"},{Kind:"resource_coverage",Status:"not_requested"}},n)
 }
 id:="00000000-0000-0000-0000-000000000001"
 a:=GapWorkspaceInput{"native",159,[]GapEndpointInput{{id,2,makeReport("native",159)}}}
 b:=GapWorkspaceInput{"native",292,[]GapEndpointInput{{id,2,makeReport("native",292)}}}
 r:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{a,b});q:=r.Queue
 if q==nil||q.Total!=8||q.Checks!=r.Checks||q.ContextReviews!=0||r.Collections!=2{t.Fatal(r)}
 for _,v:=range q.Items{switch v.CollectionKind{case "resource_coverage":if v.Checks!=2||len(v.CheckKinds)!=2||v.Kind!="review_unrequested_requirement"{t.Fatal(v)};case "maintenance_baseline":if v.Checks!=2||len(v.ActionRevisions)!=2||v.ActionRevisions[0]!=3||v.ActionRevisions[1]!=6{t.Fatal(v)};case "system_marker_time":if v.Checks!=6||v.CollectionID!=1||v.Kind!="review_bounded_context"{t.Fatal(v)}}}
 x,_:=json.Marshal(q);y,_:=json.Marshal(SummarizeFleetHypothesisGaps([]GapWorkspaceInput{b,a}).Queue);if string(x)!=string(y){t.Fatal(string(x),string(y))}
 for _,tc:=range []struct{name,status,kind string}{{"invalid","invalid_context","validate_context"},{"unavailable","evidence_context_unavailable","review_coverage"},{"absent","selected_code_not_observed_unverified","review_selected_code_coverage"}}{t.Run(tc.name,func(t *testing.T){w:=GapWorkspaceInput{"native",159,[]GapEndpointInput{{id,2,HypothesisConfirmationReport{Source:"native",Code:159,Status:tc.status}}}};v:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{w});if v.Queue==nil||v.Queue.Total!=1||v.Queue.ContextReviews!=1||v.Queue.Items[0].Kind!=tc.kind{t.Fatal(v)}})}
 a.Endpoints[0].Confirmation.Checks++
 if v:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{a});v.Queue!=nil||v.Status!="invalid_workspace_context"{t.Fatal(v)}
}

func TestHypothesisGapQueueLimit(t *testing.T){
 inputs:=[]GapWorkspaceInput{}
 for code:=uint32(1);code<=2;code++{w:=GapWorkspaceInput{Source:"synthetic",Code:code};for i:=1;i<=40;i++{w.Endpoints=append(w.Endpoints,GapEndpointInput{fmt.Sprintf("00000000-0000-0000-0000-%012d",i),i+1,HypothesisConfirmationReport{Source:w.Source,Code:code,Status:"evidence_context_unavailable"}})};inputs=append(inputs,w)}
 r:=SummarizeFleetHypothesisGaps(inputs);if r.Queue==nil||r.Queue.Total!=80||r.Queue.Omitted!=16||len(r.Queue.Items)!=64||r.Queue.ContextReviews!=80||r.DistinctDevices!=40{t.Fatal(r)}
}
