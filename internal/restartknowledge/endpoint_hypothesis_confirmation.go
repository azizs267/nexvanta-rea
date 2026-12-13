package restartknowledge

import "time"

// Only consume readiness and receipt projections for the exact endpoint
// and request. The authorized workspace reader supplies selected evidence.
func ReviewEndpointHypothesisConfirmation(endpoint EndpointDiagnosticReport,source string,code uint32,now time.Time) HypothesisConfirmationReport {
 invalid:=ReviewHypothesisConfirmation(EmptySelectedHypothesisEvidence(source,code,"invalid_context"),nil,now)
 e:=endpoint.SelectedHypothesis
 if e==nil||e.Source!=source||e.Code!=code||!workspaceDeviceID.MatchString(endpoint.Device)||endpoint.RequestRevision<2||endpoint.RequestRevision>65{return invalid}
 rows:=[]ConfirmationCollection{}
 for _,v:=range endpoint.Evidence{
  if v.Device!=endpoint.Device||v.RequestRevision!=endpoint.RequestRevision{return invalid}
  c:=ConfirmationCollection{Kind:v.Kind,Status:v.Status,Stage:v.Stage,ID:v.CollectionID}
  if v.Receipt!=nil&&v.Validation!=nil&&((v.Kind=="system_marker_time"&&v.Receipt.Status=="post_request_context_marker_review_required")||(v.Kind=="refresh_system"&&v.Receipt.Status=="post_request_snapshot_available")){
   c.CollectedAt=v.Receipt.CollectedAt;c.ReceivedAt=v.Receipt.ReceivedAt
   c.Code=v.Validation.Code;c.MatchingBoots=v.Validation.MatchingBoots;c.ValidationStatus=v.Validation.Status
  }
  rows=append(rows,c)
 }
 return ReviewHypothesisConfirmation(*e,rows,now)
}
