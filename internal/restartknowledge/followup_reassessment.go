package restartknowledge

import "time"

// FollowupAction is the latest validated reported action, with either a
// live rule reassessment or the retained outcome of its subsequent review.
type FollowupAction struct {
 At time.Time
 Revision int
 ReviewedAt *time.Time
 Outcome string
}

type FollowupActionReview struct {
 Status string `json:"status"`
 Basis string `json:"basis,omitempty"`
 ActionRevision int `json:"action_revision,omitempty"`
 ActionAt *time.Time `json:"action_at,omitempty"`
 ReviewedAt *time.Time `json:"reviewed_at,omitempty"`
 Outcome string `json:"outcome,omitempty"`
 Check string `json:"check"`
}

// ReviewFollowupAction uses the existing rule reassessment contract. It does
// not establish code-specific causality or prove that a request was fulfilled.
func ReviewFollowupAction(t FollowupTask, requested, now time.Time) FollowupActionReview {
 out:=FollowupActionReview{Status:"invalid_action_context",Check:"Review invalid or incomplete action history before interpreting progress."}
 if requested.IsZero()||now.IsZero()||requested.After(now){return out}
 if t.Status!="task_available"{out.Status="task_context_unavailable";out.Check="Obtain valid same-source restart task context.";return out}
 a:=t.Action
 if a==nil{
  if t.Stage=="awaiting_reassessment"{return out}
  out.Status="no_reported_action";out.Check="Review whether a maintenance action needs to be reported.";return out
 }
 if a.At.IsZero()||a.At.After(now)||a.Revision<3||a.Revision>t.Revision||t.LastActivity.After(now)||a.At.After(t.LastActivity){return out}
 switch a.Outcome{case "signal_persists","no_current_signal_unverified","evidence_unavailable","awaiting_post_action_observation","awaiting_post_action_window","insufficient_post_action_coverage":default:return out}
 basis:="current_rule_reassessment"
 if a.ReviewedAt==nil{
  if t.Stage!="awaiting_reassessment"||a.Revision!=t.Revision||!a.At.Equal(t.LastActivity)||a.Outcome!=t.Reassessment{return out}
 }else{
  if (t.Stage!="assigned"&&t.Stage!="investigating")||a.Revision>=t.Revision||a.ReviewedAt.Before(a.At)||a.ReviewedAt.After(t.LastActivity){return out}
  basis="retained_operator_review"
 }
 if !a.At.After(requested){out.Status="no_post_request_action";out.Check="Latest reported action is not strictly after the latest request; review whether a new action is needed.";return out}
 out.Basis=basis;out.ActionRevision=a.Revision;at:=a.At.UTC();out.ActionAt=&at
 if a.ReviewedAt!=nil{v:=a.ReviewedAt.UTC();out.ReviewedAt=&v}
 out.Outcome=a.Outcome
 switch a.Outcome{
 case "signal_persists":out.Status="persistent_signal_observed";out.Check="Review persistent rule evidence and compare original restart observations before repeating maintenance."
 case "no_current_signal_unverified":out.Status="no_signal_unverified";out.Check="Review observation coverage; absence of a current rule signal is not verified recovery."
 case "awaiting_post_action_observation","awaiting_post_action_window":out.Status="observation_pending";out.Check="Obtain eligible post-action observations and allow the required comparison window."
 default:out.Status="evidence_unavailable";out.Check="Review missing or insufficient post-action evidence."
 }
 if basis=="retained_operator_review"{out.Check="Retained review only; not a current reassessment. "+out.Check}
 return out
}
