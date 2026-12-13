package restartknowledge

import (
 "reflect"
 "sort"
 "time"
)

type ReadinessRequirement struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 Recommended bool `json:"currently_recommended"`
 CollectionID int `json:"collection_id,omitempty"`
 Stage string `json:"reported_stage,omitempty"`
 Status string `json:"status"`
}

type InvestigationReadiness struct {
 Status string `json:"status"`
 Total int `json:"requirements"`
 Supported int `json:"supported_for_bounded_review"`
 Pending int `json:"pending_requirements"`
 Items []ReadinessRequirement `json:"items"`
 Limitation string `json:"limitation"`
}

func requirementStatus(v TrackedCollection, code uint32, now time.Time) string {
 r,e:=v.ReceiptReview,v.EvidenceValidation
 if r==nil||e==nil||e.Code!=code{return "validation_unavailable"}
 switch r.Status{
 case "endpoint_unavailable":return "endpoint_unavailable"
 case "manual_evidence_review_required":return "manual_review_required"
 case "eligible_snapshot_unavailable","snapshot_not_strictly_post_request":return "awaiting_eligible_snapshot"
 case "post_request_snapshot_available","post_request_context_marker_review_required":
 default:return "validation_unavailable"
 }
 if r.CollectedAt==nil||r.ReceivedAt==nil||!r.CollectedAt.After(v.OpenedAt)||r.ReceivedAt.Before(*r.CollectedAt)||r.ReceivedAt.After(now)||now.Sub(*r.CollectedAt)>15*time.Minute||!v.SystemSnapshotAvailable{return "validation_unavailable"}
 if v.Kind=="refresh_system"&&r.Status!="post_request_snapshot_available"||v.Kind=="system_marker_time"&&r.Status!="post_request_context_marker_review_required"||v.Kind!="refresh_system"&&v.Kind!="system_marker_time"{return "validation_unavailable"}
 if e.MatchingBoots<0||e.MatchingBoots>MaxSignatures||e.PostRequestBoots<0||e.PostRequestBoots>e.MatchingBoots||e.PostRequestMarkers<0||e.PostRequestMarkers>100{return "validation_unavailable"}
 switch e.Status{
 case "association_unresolved":return "association_unresolved"
 case "selected_code_references_available":if e.MatchingBoots>0{return "supported_for_bounded_review"}
 case "selected_code_not_observed_unverified":if e.MatchingBoots==0&&e.PostRequestMarkers==0{if v.Kind=="refresh_system"{return "supported_for_bounded_review"};return "selected_marker_unavailable"}
 }
 return "validation_unavailable"
}

// ReviewInvestigationReadiness joins the current recommendations and latest
// retained collection per kind. It never changes the collection lifecycle.
func ReviewInvestigationReadiness(w ClusterWorkspace,f FollowupReport,t CollectionTracking,now time.Time) InvestigationReadiness {
 invalid:=InvestigationReadiness{Status:"invalid_context",Items:[]ReadinessRequirement{},Limitation:"Read-only bounded requirements, not a root-cause or repair readiness verdict. Supported means evidence is available for review, not that a request is fulfilled. Reported receipt, review and gap remain separate. Includes latest current-request collection per kind and current recommendations; superseded requests excluded."}
 expected:=ReviewCollectionTracking(w,f,now)
 if expected.Status=="invalid_context"||expected.Status!=t.Status||expected.Revision!=t.Revision||len(expected.Items)!=len(t.Items){return invalid}
 a:=reviewAccountability(w,f,now,WorkspaceReviewLimit)
 if a.Status!="review_available"&&a.Status!="no_followup_requests"{return invalid}
 type key struct{device string;request int;kind string}
 requirements:=map[key]ReadinessRequirement{}
 for _,r:=range a.Rows{
  if r.Collection==nil||r.Collection.Status=="invalid_input"{return invalid}
  for _,advice:=range r.Collection.Items{
   k:=key{r.Device,r.RequestRevision,advice.Kind}
   requirements[k]=ReadinessRequirement{Device:k.device,RequestRevision:k.request,Kind:k.kind,Recommended:true,Status:"not_requested"}
  }
 }
 for i,v:=range t.Items{
  base:=v;base.ReceiptReview=nil;base.EvidenceValidation=nil
  if !reflect.DeepEqual(base,expected.Items[i]){return invalid}
  if !v.CurrentRequest{continue}
  k:=key{v.Device,v.RequestRevision,v.Kind}
  old:=requirements[k]
  if old.CollectionID>v.CollectionID{continue}
  requirements[k]=ReadinessRequirement{Device:k.device,RequestRevision:k.request,Kind:k.kind,Recommended:old.Recommended,CollectionID:v.CollectionID,Stage:v.Stage,Status:requirementStatus(v,w.Code,now)}
 }
 out:=invalid;out.Status="no_requirements_identified"
 for _,r:=range requirements{
  out.Items=append(out.Items,r)
  if r.Status=="supported_for_bounded_review"{out.Supported++}else{out.Pending++}
 }
 sort.Slice(out.Items,func(i,j int)bool{a,b:=out.Items[i],out.Items[j];if a.Device!=b.Device{return a.Device<b.Device};if a.RequestRevision!=b.RequestRevision{return a.RequestRevision<b.RequestRevision};return a.Kind<b.Kind})
 out.Total=len(out.Items)
 if out.Total>0{out.Status="bounded_requirements_supported";if out.Pending>0{out.Status="requirements_pending"}}
 return out
}
