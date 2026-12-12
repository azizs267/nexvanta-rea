package restartknowledge

// ReliabilityAnswer is a deterministic, read-only rule-level response.
type ReliabilityAnswer struct {
 Label string
 Status string
 Answer string
 Checks []string
}

func ValidReliabilityQuestion(issue, q string) bool {
 switch issue {case "EW-CPU", "EW-RAM", "EW-APP": default: return false}
 switch q {case "current", "maintenance-history", "next-checks": return true}; return false
}

func AnswerReliability(issue, q string, enabled bool, current, history string, kinds []string) ReliabilityAnswer {
 out:=ReliabilityAnswer{Status:"unsupported_question",Answer:"Select a supported reliability question.",Checks:[]string{}}
 if !ValidReliabilityQuestion(issue,q){return out}
 var check string
 switch issue {
 case "EW-CPU":out.Label="CPU pressure";check="Review authorized process-level CPU usage and sustained sample coverage."
 case "EW-RAM":out.Label="Memory pressure";check="Review authorized memory usage, commit pressure and process working sets."
 case "EW-APP":out.Label="Application crash warning";check="Compare authorized application event signatures, versions and crash evidence."
 }
 if !enabled{out.Status="disabled_history_only";out.Answer="Endpoint disabled; current assessment and recommendations suppressed.";return out}
 out.Status="evidence_unavailable"
 currentStatus:="answered"
 var summary string
 switch current {
 case "review_current_signal":summary=out.Label+" was observed at the retained evaluation. Root cause remains unknown."
 case "no_current_signal_unverified":summary="No qualifying warning at the retained evaluation; this is not a verified repair.";check="Review eligible observation coverage."
 case "reassessment_incomplete":summary="Maintenance reassessment is incomplete.";check="Obtain eligible baseline or post-action evidence.";currentStatus="evidence_unavailable"
 case "current_evidence_unavailable","incident_not_retained":summary="Eligible current evidence is unavailable.";check="Obtain a fresh authorized evaluation.";currentStatus="evidence_unavailable"
 default:out.Answer="Current evidence is invalid or unavailable.";return out
 }
 if q=="current"{out.Status=currentStatus;out.Answer=summary;out.Checks=append(out.Checks,check);return out}
 seen:=map[string]bool{}
 if len(kinds)>8||(history=="review_available")!=(len(kinds)>0){out.Answer="Historical guidance is unavailable.";return out}
 for _,k:=range kinds{switch k{case "review_later_persistence","review_persistent_signal","obtain_missing_observation":seen[k]=true;default:out.Answer="Historical guidance is unavailable.";return out}}
 switch history {
 case "review_available":out.Status="answered";out.Answer="Retained outcomes support historical evidence review, not a verified repair."
 case "no_additional_checks":out.Status="answered";out.Answer="No additional historical check is supported; no repair is verified."
 case "no_retained_history":out.Answer="No retained maintenance observations are available."
 default:out.Answer="Historical guidance is unavailable."
 }
 if q=="next-checks"{out.Answer=summary+" "+out.Answer;out.Checks=append(out.Checks,check);if currentStatus!="answered"{out.Status=currentStatus}}
 if seen["review_later_persistence"]{out.Checks=append(out.Checks,"Compare earlier unverified no-signal and later persistent observations.")}
 if seen["review_persistent_signal"]{out.Checks=append(out.Checks,"Review prior reported actions and persistent signals before repeating maintenance.")}
 if seen["obtain_missing_observation"]{out.Checks=append(out.Checks,"Collect missing eligible historical evidence.")}
 return out
}
