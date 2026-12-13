package restartknowledge

import "time"

// Advisory review intervals, not contractual SLAs or failure severity.
type GapReviewAge struct {
 Status string `json:"status"`
 Basis string `json:"basis"`
 Since time.Time `json:"since"`
 ReviewAfterHours int `json:"review_after_hours"`
 Due bool `json:"review_due"`
}

// Current decision age uses the reported decision timestamp; without a
// current decision, request age is only a proxy, not the age of the gap.
func AssessGapReviewAge(requested, now time.Time, current, previous *GapDispositionEvent) GapReviewAge {
 invalid:=GapReviewAge{Status:"invalid_context"}
 if requested.IsZero()||now.IsZero()||requested.After(now)||current!=nil&&previous!=nil{return invalid}
 out:=GapReviewAge{Status:"pending_review",Basis:"request_age_not_gap_age",Since:requested.UTC(),ReviewAfterHours:24}
 if previous!=nil {
  if previous.At.Before(requested)||previous.At.After(now){return invalid}
  out.Status="changed_context_review";out.Basis="previous_decision_at";out.Since=previous.At.UTC();out.ReviewAfterHours=0;out.Due=true;return out
 }
 if current!=nil {
  if current.At.Before(requested)||current.At.After(now){return invalid}
  out.Basis="current_decision_at";out.Since=current.At.UTC()
  switch current.Decision {
  case "followup_required":out.Status="followup_review"
  case "manual_review_required":out.Status="manual_review"
  case "deferred_review":out.Status="deferred_review";out.ReviewAfterHours=72
  case "reviewed_gap":out.Status="reviewed_gap_recheck";out.ReviewAfterHours=168
  default:return invalid
  }
 }
 out.Due=now.Sub(out.Since)>=time.Duration(out.ReviewAfterHours)*time.Hour
 return out
}

type GapReviewAgingCounts struct {
 PendingDue int `json:"pending_request_review_due"`
 ChangedContext int `json:"changed_context_review_due"`
 FollowupDue int `json:"followup_review_due"`
 ManualDue int `json:"manual_review_due"`
 DeferredDue int `json:"deferred_review_due"`
 ReviewedDue int `json:"reviewed_gap_recheck_due"`
}
func (c GapReviewAgingCounts) Due() int {return c.PendingDue+c.ChangedContext+c.FollowupDue+c.ManualDue+c.DeferredDue+c.ReviewedDue}
func (c *GapReviewAgingCounts) record(a GapReviewAge) bool {
 switch a.Status {
 case "pending_review":if a.Due{c.PendingDue++}
 case "changed_context_review":if !a.Due{return false};c.ChangedContext++
 case "followup_review":if a.Due{c.FollowupDue++}
 case "manual_review":if a.Due{c.ManualDue++}
 case "deferred_review":if a.Due{c.DeferredDue++}
 case "reviewed_gap_recheck":if a.Due{c.ReviewedDue++}
 default:return false
 }
 return true
}
func (c GapReviewAgingCounts) valid(d GapDecisionCounts) bool {
 for _,n:=range []int{c.PendingDue,c.ChangedContext,c.FollowupDue,c.ManualDue,c.DeferredDue,c.ReviewedDue}{if n<0||n>448{return false}}
 return c.PendingDue+c.ChangedContext<=d.Pending&&c.ChangedContext<=d.Noncurrent&&c.FollowupDue<=d.Followup&&c.ManualDue<=d.Manual&&c.DeferredDue<=d.Deferred&&c.ReviewedDue<=d.Reviewed
}
func (c *GapReviewAgingCounts) add(b GapReviewAgingCounts){c.PendingDue+=b.PendingDue;c.ChangedContext+=b.ChangedContext;c.FollowupDue+=b.FollowupDue;c.ManualDue+=b.ManualDue;c.DeferredDue+=b.DeferredDue;c.ReviewedDue+=b.ReviewedDue}
