package restartknowledge

import "strconv"

// EvidenceTriage is advisory. It never suppresses a stale acknowledgement.
type EvidenceTriage struct {
 Status string `json:"status"`
 Primary string `json:"primary_review"`
 Categories []string `json:"categories"`
 Check string `json:"check"`
}

func TriageEvidenceDelta(d EvidenceDelta) EvidenceTriage {
 out:=EvidenceTriage{Status:"invalid_delta",Primary:"manual_review",Categories:[]string{},Check:"Review inconsistent diagnostic change context."}
 if d.Code==0||len(d.Changes)>15{return out}
 switch d.Status{
 case "baseline_unavailable","other_projection_change","unchanged":
  if len(d.Changes)!=0{return out}
  out.Status=d.Status
  switch d.Status{
  case "baseline_unavailable":out.Check="Retain a new evidence baseline; prior details are unavailable."
  case "other_projection_change":out.Check="Review the changed projection; specific differences are not available."
  case "unchanged":out.Primary="no_delta_observed";out.Check="No projected delta observed; this does not verify recovery."
  }
  return out
 case "changes_observed":if len(d.Changes)==0{return out}
 default:return out
 }
 flags:=map[string]bool{}
 seen:=map[string]bool{}
 boundaryChanged:=false
 for _,c:=range d.Changes{
  switch c.Kind{case "request_revision","task_identity","action_revision","action_time","review_time","action_basis":boundaryChanged=true}
 }
 eligibleSignatureStatus:=func(s string)bool{return s=="later_cluster_code_observed"||s=="no_cluster_code_observed_unverified"}
 comparableCounts:=!boundaryChanged
 for _,c:=range d.Changes{if c.Kind=="selected_code_status"&&(!eligibleSignatureStatus(c.Before)||!eligibleSignatureStatus(c.After)){comparableCounts=false}}
 for _,c:=range d.Changes{
  if seen[c.Kind]||c.Before==c.After{return out};seen[c.Kind]=true
  switch c.Kind{
  case "system_snapshot":
   switch {
   case c.Before=="eligible"&&c.After=="eligible_new_generation":flags["snapshot_refresh"] = true
   case c.Before=="eligible"&&c.After=="unavailable":flags["evidence_degradation"] = true
   case c.Before=="unavailable"&&c.After=="eligible":flags["evidence_availability_change"] = true
   default:return out
   }
  case "selected_code_observation_count":
   before,e1:=strconv.Atoi(c.Before);after,e2:=strconv.Atoi(c.After)
   if c.Before!="unavailable"&&(e1!=nil||before<0||before>MaxSignatures)||c.After!="unavailable"&&(e2!=nil||after<0||after>MaxSignatures){return out}
   flags["signature_observation_change"]=true
   if c.After=="unavailable"{flags["evidence_degradation"]=true}else if c.Before=="unavailable"{flags["evidence_availability_change"]=true}else if comparableCounts&&e1==nil&&e2==nil&&after>before{flags["selected_code_count_increased"]=true}
  case "selected_code_status":
   flags["signature_observation_change"]=true
   switch c.After{case "not_available","baseline_unavailable","later_evidence_unavailable","record_identity_overlap_unresolved","invalid_signature_context","cluster_code_not_in_baseline":flags["evidence_degradation"]=true;case "later_cluster_code_observed","no_cluster_code_observed_unverified":if !eligibleSignatureStatus(c.Before){flags["evidence_availability_change"]=true};default:return out}
  case "request_revision":flags["request_change"]=true
  case "task_context":
   flags["maintenance_context_change"]=true
   if c.After!="task_available"{flags["evidence_degradation"]=true}
  case "task_identity","task_revision","task_stage","action_revision","action_time","review_time","action_basis":flags["maintenance_context_change"]=true
  case "rule_reassessment","action_status","action_outcome":
   flags["rule_observation_change"]=true
   switch c.After{case "signal_persists","persistent_signal_observed":flags["persistent_rule_observation"]=true;case "evidence_unavailable","insufficient_post_action_coverage","invalid_action_context","task_context_unavailable":flags["evidence_degradation"]=true}
  default:return out
  }
 }
 order:=[]string{"evidence_degradation","selected_code_count_increased","persistent_rule_observation","signature_observation_change","rule_observation_change","request_change","maintenance_context_change","evidence_availability_change","snapshot_refresh"}
 for _,k:=range order{if flags[k]{out.Categories=append(out.Categories,k)}}
 out.Status="review_available";out.Primary=out.Categories[0]
 switch out.Primary{
 case "evidence_degradation":out.Check="Resolve missing or conflicting evidence before interpreting other changes."
 case "selected_code_count_increased","persistent_rule_observation","signature_observation_change","rule_observation_change":out.Check="Review original bounded observations and their timing; a count change is not proof of a new failure."
 case "request_change","maintenance_context_change":out.Check="Review the latest request and recorded task activity; activity is not verified repair."
 case "evidence_availability_change":out.Check="Review newly eligible evidence and its coverage."
 case "snapshot_refresh":out.Check="Only the projected snapshot generation changed; inspect if needed. This does not establish unchanged raw events or health."
 }
 return out
}
