package main

import (
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

// Reuse current follow-up and validated readiness projections without
// constructing complete per-endpoint activity and resolution reports.
func makeFleetHypothesisGaps(s State,now time.Time) restartknowledge.FleetHypothesisGaps {
 _,readiness,ok:=makeFleetInvestigationInputs(s,now)
 return makeFleetHypothesisGapsFromInputs(s,readiness,ok,now)
}

func makeFleetHypothesisGapsFromInputs(s State,projections []restartknowledge.ReadinessInput,ok bool,now time.Time) restartknowledge.FleetHypothesisGaps {
 invalid:=restartknowledge.EmptyFleetHypothesisGaps("invalid_workspace_context")
 if !ok{return invalid}
 inputs:=[]restartknowledge.GapWorkspaceInput{}
 for _,projection:=range projections{
  w,f,t:=projection.Workspace,projection.Followups,projection.Tracking
  readiness:=restartknowledge.ReviewInvestigationReadiness(w,f,t,now)
  if readiness.Status=="invalid_context"{return invalid}
  endpoints:=map[string]*restartknowledge.EndpointDiagnosticReport{}
  for _,r:=range f.Rows{
   if _,ok:=endpoints[r.Device];ok{return invalid}
   endpoints[r.Device]=&restartknowledge.EndpointDiagnosticReport{EndpointDiagnosticSummary:restartknowledge.EndpointDiagnosticSummary{Device:r.Device,RequestRevision:r.RequestRevision,RequestedAt:r.RequestedAt},Evidence:[]restartknowledge.DiagnosticReportEvidence{}}
  }
  collections:=map[int]restartknowledge.TrackedCollection{}
  for _,v:=range t.Items{
   if _,ok:=collections[v.CollectionID];ok{return invalid}
   collections[v.CollectionID]=v
  }
  for _,v:=range readiness.Items{
   endpoint:=endpoints[v.Device]
   if endpoint==nil||endpoint.RequestRevision!=v.RequestRevision{return invalid}
   item:=restartknowledge.DiagnosticReportEvidence{ReadinessRequirement:v}
   if v.CollectionID!=0{
    c,ok:=collections[v.CollectionID]
    if !ok||!c.CurrentRequest||c.Device!=v.Device||c.RequestRevision!=v.RequestRevision||c.Kind!=v.Kind{return invalid}
    item.Receipt=c.ReceiptReview;item.Validation=c.EvidenceValidation
   }
   endpoint.Evidence=append(endpoint.Evidence,item)
  }
  input:=restartknowledge.GapWorkspaceInput{Source:w.Source,Code:w.Code,Endpoints:[]restartknowledge.GapEndpointInput{}}
  for _,r:=range f.Rows{
   endpoint:=endpoints[r.Device]
   selected:=makeSelectedHypothesisEvidence(s,r.Device,w.Source,w.Code,now)
   endpoint.SelectedHypothesis=&selected
   confirmation:=restartknowledge.ReviewEndpointHypothesisConfirmation(*endpoint,w.Source,w.Code,now)
   input.Endpoints=append(input.Endpoints,restartknowledge.GapEndpointInput{Device:r.Device,RequestRevision:r.RequestRevision,Confirmation:confirmation})
  }
  inputs=append(inputs,input)
 }
 return restartknowledge.SummarizeFleetHypothesisGaps(inputs)
}
