package restartknowledge

import "time"

// Use only the latest collection for the exact current request and kind.
// A newer snapshot can inform a historical finding without proving what
// evidence the operator saw. Released assignments are not compared.
func findingObservation(w ClusterWorkspace, a AssignmentEvent, t CollectionTracking, now time.Time) FindingObservation {
 out:=FindingObservation{Status:"unavailable"}
 if a.Kind!="refresh_system"&&a.Kind!="system_marker_time"{out.Status="manual_review_required";return out}
 var latest *TrackedCollection
 for i:=range t.Items{
  v:=&t.Items[i]
  if !v.CurrentRequest||v.Device!=a.Device||v.RequestRevision!=a.RequestRevision||v.Kind!=a.Kind{continue}
  if latest==nil||v.CollectionID>latest.CollectionID{latest=v}
 }
 if latest==nil{return out}
 status:=requirementStatus(*latest,w.Code,now)
 switch status{
 case "awaiting_eligible_snapshot","validation_unavailable","manual_review_required":out.Status=status;return out
 case "endpoint_unavailable":return out
 case "supported_for_bounded_review","selected_marker_unavailable","association_unresolved":
 default:out.Status="validation_unavailable";return out
 }
 r,e:=latest.ReceiptReview,latest.EvidenceValidation
 if r==nil||e==nil||r.CollectedAt==nil||r.ReceivedAt==nil{out.Status="validation_unavailable";return out}
 return FindingObservation{Status:e.Status,OpenedAt:latest.OpenedAt,CollectedAt:*r.CollectedAt,ReceivedAt:*r.ReceivedAt,MatchingBoots:e.MatchingBoots}
}
