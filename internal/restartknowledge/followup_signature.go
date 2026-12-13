package restartknowledge

// FollowupSignatureReview describes numeric evidence, independently of the
// rule reassessment. No matching observation is not proof of repair.
type FollowupSignatureReview struct {
 Status string `json:"status"`
 MatchingObservations int `json:"matching_boot_observations"`
 Check string `json:"check"`
}

func CompareFollowupSignature(code uint32, baseline, current []Signature, eligible bool) FollowupSignatureReview {
 out:=FollowupSignatureReview{Status:"invalid_signature_context",Check:"Review invalid signature evidence before comparison."}
 if code==0||!Valid(baseline){return out}
 if len(baseline)==0{out.Status="baseline_unavailable";out.Check="Obtain an eligible action-time baseline for future comparisons.";return out}
 found:=false
 for _,s:=range baseline{if s.Code==code{found=true}}
 if !found{out.Status="cluster_code_not_in_baseline";out.Check="Do not associate this reported action with the selected cluster code.";return out}
 if !eligible{out.Status="later_evidence_unavailable";out.Check="Obtain fresh, unambiguous same-source observations after the applicable action or review boundary.";return out}
 status,matches:=Compare(baseline,current)
 switch status{
 case "record_identity_overlap_unresolved":out.Status=status;out.Check="Resolve overlapping System record identities before interpreting later observations."
 case "later_same_numeric_code_observed","no_matching_observation_unverified":
  for _,s:=range matches{if s.Code==code{out.MatchingObservations++}}
  out.Status="no_cluster_code_observed_unverified";out.Check="Review bounded observation coverage; absence of this code is not verified recovery."
  if out.MatchingObservations>0{out.Status="later_cluster_code_observed";out.Check="Compare the later numeric code evidence with the action-time baseline; equality does not establish a shared cause or failed repair."}
 }
 return out
}
