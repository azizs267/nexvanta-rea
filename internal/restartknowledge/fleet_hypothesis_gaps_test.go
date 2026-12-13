package restartknowledge

import (
 "encoding/json"
 "testing"
 "time"
)

func TestFleetHypothesisGaps(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001";other:="00000000-0000-0000-0000-000000000002"
 makeReport:=func(source string,code uint32)HypothesisConfirmationReport{
  in:=HypothesisContextInput{Source:source,Resolved:true,Boots:[]HypothesisBoot{{1,code},{2,code}},Patterns:[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,2}}}}
  e:=ReviewSelectedHypothesisEvidence(in,code,[]SelectedBootEvidence{{1,n,[]uint64{11},nil},{2,n,[]uint64{12},nil}},n,n,n)
  return ReviewHypothesisConfirmation(e,[]ConfirmationCollection{{Kind:"system_marker_time",Status:"supported_for_bounded_review",Stage:"receipt_reported",ID:1,CollectedAt:&n,ReceivedAt:&n,Code:code,MatchingBoots:2,ValidationStatus:"selected_code_references_available"},{Kind:"resource_coverage",Status:"not_requested"}},n)
 }
 a:=GapWorkspaceInput{"native",159,[]GapEndpointInput{{id,2,makeReport("native",159)},{other,3,ReviewHypothesisConfirmation(EmptySelectedHypothesisEvidence("native",159,"endpoint_unavailable"),nil,n)}}}
 b:=GapWorkspaceInput{"synthetic",159,[]GapEndpointInput{{id,2,makeReport("synthetic",159)}}}
 r:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{a,b})
 if r.Status!="review_available"||r.Requests!=3||r.DistinctDevices!=2||r.Review!=2||r.Unavailable!=1||r.Checks!=12||r.Bounded!=6||r.Missing!=4||r.Unrequested!=2||r.Collections!=2||r.Sources[0].DistinctDevices!=2||r.Sources[1].DistinctDevices!=1{t.Fatal(r)}
 x,_:=json.Marshal(r);y,_:=json.Marshal(SummarizeFleetHypothesisGaps([]GapWorkspaceInput{b,a}));if string(x)!=string(y){t.Fatal(string(x),string(y))}
 for _,tc:=range []struct{name string;change func(*GapWorkspaceInput)}{
  {"duplicate endpoint",func(w *GapWorkspaceInput){w.Endpoints[1].Device=id}},
  {"duplicate revision",func(w *GapWorkspaceInput){w.Endpoints[1].RequestRevision=2}},
  {"wrong source",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.Source="synthetic"}},
  {"wrong code",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.Code=292}},
  {"count mismatch",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.Checks++}},
  {"bounded mismatch",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.BoundedContext--}},
  {"unknown check status",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.Rows[0].Checks[0].Status="confirmed"}},
  {"collection identity collision",func(w *GapWorkspaceInput){w.Endpoints[1].Confirmation=makeReport("native",159)}},
  {"inconsistent repeated check",func(w *GapWorkspaceInput){w.Endpoints[0].Confirmation.Rows[1].Checks[0].CollectionID=2}},
 }{t.Run(tc.name,func(t *testing.T){w:=a;w.Endpoints=append([]GapEndpointInput{},a.Endpoints...);w.Endpoints[0].Confirmation=makeReport("native",159);tc.change(&w);got:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{w});if got.Status!="invalid_workspace_context"||got.Requests!=0||len(got.Workspaces)!=0{t.Fatal(got)}})}
 if v:=SummarizeFleetHypothesisGaps([]GapWorkspaceInput{a,a});v.Status!="invalid_workspace_context"{t.Fatal(v)}
 if v:=SummarizeFleetHypothesisGaps(nil);v.Status!="no_endpoint_requests"{t.Fatal(v)}
}
