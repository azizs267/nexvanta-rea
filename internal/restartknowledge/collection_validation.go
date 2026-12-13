package restartknowledge

import "time"

// CollectionRecord contains original bounded System record metadata only.
type CollectionRecord struct {
 Record uint64
 At time.Time
 Kind string
 Code uint32
}

type CollectionEvidenceReview struct {
 Status string `json:"status"`
 Code uint32 `json:"selected_code"`
 MatchingBoots int `json:"matching_boot_observations"`
 PostRequestBoots int `json:"post_request_boot_observations"`
 PostRequestMarkers int `json:"post_request_marker_records"`
 Check string `json:"check"`
}

// ReviewCollectionEvidence assesses the current 24-hour dossier after receipt
// correlation. Boot and marker timestamps are distinct, not failure onset.
func ReviewCollectionEvidence(code uint32, opened time.Time, receipt CollectionReceiptReview, associations bool, rows []Signature, records []CollectionRecord, now time.Time) CollectionEvidenceReview {
 out:=CollectionEvidenceReview{Status:"receipt_not_eligible",Code:code,Check:"Obtain eligible post-request System evidence before reviewing selected markers."}
 if receipt.Status=="manual_evidence_review_required"{out.Status="manual_review_required";out.Check="Review the authorized evidence requirement manually.";return out}
 if receipt.Status!="post_request_snapshot_available"&&receipt.Status!="post_request_context_marker_review_required"{return out}
 out.Status="invalid_evidence_context";out.Check="Review inconsistent record identity, timestamp or code references."
 if code==0||now.IsZero()||opened.IsZero()||receipt.CollectedAt==nil||receipt.ReceivedAt==nil{return out}
 collected,received:=*receipt.CollectedAt,*receipt.ReceivedAt
 if !collected.After(opened)||received.Before(collected)||received.After(now)||now.Sub(collected)>15*time.Minute{return out}
 if !associations{out.Status="association_unresolved";out.Check="Resolve unavailable or ambiguous boot and numeric marker associations before comparing observations.";return out}
 if !Valid(rows)||len(records)>100{return out}
 byID:=map[uint64]CollectionRecord{}
 for _,r:=range records{
  if r.Record==0||r.At.IsZero()||r.At.After(collected)||r.At.Before(collected.Add(-48*time.Hour)){return out}
  if _,exists:=byID[r.Record];exists{return out}
  if (r.Kind!="boot"||r.Code!=0)&&(r.Kind!="marker"||r.Code==0){return out}
  byID[r.Record]=r
 }
 matches,boots,markers:=0,0,0
 for _,s:=range rows{
  b,ok:=byID[s.BootRecord];if !ok||b.Kind!="boot"||b.At.Before(collected.Add(-24*time.Hour)){return out}
  for _,id:=range s.EvidenceRecords{
   r,ok:=byID[id];if !ok||r.Kind!="marker"||r.Code!=s.Code{return out}
   if s.Code==code&&r.At.After(opened){markers++}
  }
  if s.Code==code{matches++;if b.At.After(opened){boots++}}
 }
 out.MatchingBoots=matches;out.PostRequestBoots=boots;out.PostRequestMarkers=markers
 out.Status="selected_code_not_observed_unverified";out.Check="No matching code in the bounded eligible dossier; coverage does not verify recovery."
 if matches>0{out.Status="selected_code_references_available";out.Check="Review original selected-code marker and boot timestamps separately; these observations do not establish failure onset, cause or collection completion."}
 return out
}
