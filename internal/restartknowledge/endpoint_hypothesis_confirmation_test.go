package restartknowledge

import (
 "testing"
 "time"
)

func TestEndpointHypothesisConfirmationJoin(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 e:=ReviewSelectedHypothesisEvidence(HypothesisContextInput{Source:"native",Resolved:true,Boots:[]HypothesisBoot{{1,159}}},159,[]SelectedBootEvidence{{BootRecord:1,At:n,Markers:[]uint64{11}}},n,n,n)
 endpoint:=EndpointDiagnosticReport{EndpointDiagnosticSummary:EndpointDiagnosticSummary{Device:id,RequestRevision:2},SelectedHypothesis:&e,Evidence:[]DiagnosticReportEvidence{{ReadinessRequirement:ReadinessRequirement{Device:id,RequestRevision:2,Kind:"system_marker_time",CollectionID:1,Stage:"receipt_reported",Status:"supported_for_bounded_review"},Receipt:&CollectionReceiptReview{Status:"post_request_context_marker_review_required",CollectedAt:&n,ReceivedAt:&n},Validation:&CollectionEvidenceReview{Status:"selected_code_references_available",Code:159,MatchingBoots:1}}}}
 r:=ReviewEndpointHypothesisConfirmation(endpoint,"native",159,n)
 if r.Status!="additional_confirmation_required"||r.BoundedContext!=1||r.Checks!=2{t.Fatal(r)}
 if r:=ReviewEndpointHypothesisConfirmation(endpoint,"synthetic",159,n);r.Status!="invalid_context"{t.Fatal(r)}
 endpoint.Evidence[0].Receipt.Status="post_request_snapshot_available"
 if r:=ReviewEndpointHypothesisConfirmation(endpoint,"native",159,n);r.Status!="additional_confirmation_required"||r.BoundedContext!=0{t.Fatal(r)}
 endpoint.Evidence[0].RequestRevision=3
 if r:=ReviewEndpointHypothesisConfirmation(endpoint,"native",159,n);r.Status!="invalid_context"{t.Fatal(r)}
}
