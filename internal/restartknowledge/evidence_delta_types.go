package restartknowledge

import "strconv"

type EvidenceDeltaItem struct {
 Kind string `json:"kind"`
 Before string `json:"before"`
 After string `json:"after"`
}

type EvidenceDelta struct {
 Status string `json:"status"`
 Code uint32 `json:"selected_code"`
 Changes []EvidenceDeltaItem `json:"changes"`
 Limitation string `json:"limitation"`
}

// Only an eligible signature comparison can establish a bounded count.
// An unavailable baseline or unresolved association is not zero observations.
func signatureDeltaObservation(v *FollowupSignatureReview)(string,string){
 if v==nil{return "not_available","unavailable"}
 switch v.Status{
 case "later_cluster_code_observed":
  if v.MatchingObservations>0&&v.MatchingObservations<=MaxSignatures{return v.Status,strconv.Itoa(v.MatchingObservations)}
 case "no_cluster_code_observed_unverified":
  if v.MatchingObservations==0{return v.Status,"0"}
 }
 return v.Status,"unavailable"
}
