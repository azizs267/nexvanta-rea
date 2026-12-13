package restartknowledge

import (
 "regexp"
 "sort"
 "time"
)

var reportDeviceID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type EndpointReportFacts struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 RequestedAt time.Time `json:"requested_at"`
 Facts ConclusionFacts `json:"facts"`
}
type DiagnosticDirection struct {
 Reason string `json:"reason"`
 Check string `json:"check"`
}
type EndpointDiagnosticSummary struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 RequestedAt time.Time `json:"requested_at"`
 Conclusion DiagnosticConclusion `json:"conclusion"`
 Directions []DiagnosticDirection `json:"investigation_directions"`
}

func addReportFacts(a *ConclusionFacts,b ConclusionFacts){
 a.Requests+=b.Requests;a.Requirements+=b.Requirements;a.Supported+=b.Supported;a.Pending+=b.Pending
 a.Findings+=b.Findings;a.Historical+=b.Historical;a.Targeted+=b.Targeted;a.NoTargeted+=b.NoTargeted;a.Omitted+=b.Omitted
 a.ResolutionCurrent+=b.ResolutionCurrent;a.ResolutionComplete+=b.ResolutionComplete;a.RevisedEvidence+=b.RevisedEvidence
 a.LaterCode+=b.LaterCode;a.LivePersistent+=b.LivePersistent;a.RetainedPersistent+=b.RetainedPersistent
 a.MaintenanceGap+=b.MaintenanceGap;a.SignatureGap+=b.SignatureGap;a.ObservationPending+=b.ObservationPending
 a.NoAction+=b.NoAction;a.Quiet+=b.Quiet;a.CodeAbsent+=b.CodeAbsent
}

func diagnosticDirection(reason string) string {
 switch reason{
 case "later_selected_code_observed":return "Compare original selected-code markers and later boot references with the recorded action baseline."
 case "live_signal_persists":return "Review fresh same-source restart observations before repeating maintenance."
 case "review_historical_persistence":return "Obtain eligible current evidence before interpreting retained persistence as current."
 case "targeted_reinvestigation_required":return "Review the outstanding finding comparisons and targeted re-investigation records."
 case "pending_evidence_requirements":return "Review dependency-first evidence requests, current collection status and validation gaps."
 case "maintenance_context_gap":return "Reconcile retained maintenance history and current rule observation coverage."
 case "signature_evidence_gap":return "Review baseline and later signature identities and observation boundaries."
 case "post_request_action_not_reported":return "Review whether authorized post-request maintenance activity needs to be recorded."
 case "observation_window_pending":return "Review the required observation window and eligible subsequent telemetry."
 case "quiet_rule_unverified":return "Review bounded rule coverage; no current signal does not verify repair."
 case "selected_code_absence_unverified":return "Review bounded selected-code coverage; absence does not verify recovery."
 }
 return ""
}

func diagnosticReportRank(status string) int {
 switch status{
 case "later_or_persistent_observations":return 0
 case "historical_persistence_review":return 1
 case "diagnostic_review_required":return 2
 case "followup_observation_pending":return 3
 default:return 4
 }
}

// BuildEndpointDiagnosticSummaries reconciles every current endpoint to the
// independently derived workspace conclusion. Historical findings stay in the
// workspace totals rather than being attributed to a newer endpoint request.
func BuildEndpointDiagnosticSummaries(workspace ConclusionFacts,rows []EndpointReportFacts,now time.Time)([]EndpointDiagnosticSummary,bool){
 if now.IsZero()||ConcludeDiagnosticReview(workspace).Status=="invalid_context"||len(rows)!=workspace.Requests{return nil,false}
 total:=ConclusionFacts{Findings:workspace.Historical,Historical:workspace.Historical}
 seen:=map[string]bool{};revisions:=map[int]bool{}
 out:=[]EndpointDiagnosticSummary{}
 for _,r:=range rows{
  if !reportDeviceID.MatchString(r.Device)||seen[r.Device]||r.RequestRevision<2||r.RequestRevision>65||revisions[r.RequestRevision]||r.RequestedAt.IsZero()||r.RequestedAt.After(now)||r.Facts.Requests!=1||r.Facts.Historical!=0{return nil,false}
  seen[r.Device]=true;revisions[r.RequestRevision]=true
  c:=ConcludeDiagnosticReview(r.Facts);if c.Status=="invalid_context"{return nil,false}
  item:=EndpointDiagnosticSummary{Device:r.Device,RequestRevision:r.RequestRevision,RequestedAt:r.RequestedAt.UTC(),Conclusion:c,Directions:[]DiagnosticDirection{}}
  for _,reason:=range c.ReviewReasons{check:=diagnosticDirection(reason);if check==""{return nil,false};item.Directions=append(item.Directions,DiagnosticDirection{reason,check})}
  addReportFacts(&total,r.Facts);out=append(out,item)
 }
 if total!=workspace{return nil,false}
 sort.Slice(out,func(i,j int)bool{a,b:=out[i],out[j];ra,rb:=diagnosticReportRank(a.Conclusion.Status),diagnosticReportRank(b.Conclusion.Status);if ra!=rb{return ra<rb};if !a.RequestedAt.Equal(b.RequestedAt){return a.RequestedAt.Before(b.RequestedAt)};return a.Device<b.Device})
 return out,true
}
