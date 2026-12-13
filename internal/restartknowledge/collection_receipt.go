package restartknowledge

import "time"

// SystemReceipt is server-validated snapshot metadata, not an upload or job receipt.
type SystemReceipt struct {
 Device string
 Source string
 CollectedAt time.Time
 ReceivedAt time.Time
}

type CollectionReceiptReview struct {
 Status string `json:"status"`
 CollectedAt *time.Time `json:"collected_at,omitempty"`
 ReceivedAt *time.Time `json:"received_at,omitempty"`
 Limitation string `json:"limitation"`
}

// CorrelateCollectionReceipt considers only the latest eligible System snapshot.
// The snapshot must have been collected and received strictly after opening.
func CorrelateCollectionReceipt(source string,item TrackedCollection,endpointAvailable bool,receipt *SystemReceipt,now time.Time) CollectionReceiptReview {
 out:=CollectionReceiptReview{Status:"invalid_context",Limitation:"Temporal correlation with the latest eligible same-source System snapshot only. Not a causal response, completed collection job, marker validation or verified repair. Older receipts may no longer be retained."}
 if !validWorkspaceKey(source,1)||now.IsZero()||!workspaceDeviceID.MatchString(item.Device)||item.CollectionID<1||item.OpenedAt.IsZero()||item.OpenedAt.After(now)||!validCollectionKind(item.Kind){return out}
 if !item.CurrentRequest{out.Status="superseded_request";return out}
 if !endpointAvailable{out.Status="endpoint_unavailable";return out}
 switch item.Kind{case "refresh_system","system_marker_time":default:out.Status="manual_evidence_review_required";return out}
 if receipt==nil{out.Status="eligible_snapshot_unavailable";return out}
 if receipt.Device!=item.Device||receipt.Source!=source||receipt.CollectedAt.IsZero()||receipt.ReceivedAt.IsZero()||receipt.CollectedAt.After(receipt.ReceivedAt)||receipt.ReceivedAt.After(now)||now.Sub(receipt.CollectedAt)>15*time.Minute{return out}
 collected,received:=receipt.CollectedAt.UTC(),receipt.ReceivedAt.UTC()
 out.CollectedAt=&collected;out.ReceivedAt=&received
 if !collected.After(item.OpenedAt)||!received.After(item.OpenedAt){out.Status="snapshot_not_strictly_post_request";return out}
 out.Status="post_request_snapshot_available"
 if item.Kind=="system_marker_time"{out.Status="post_request_context_marker_review_required"}
 return out
}
