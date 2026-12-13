package restartknowledge

import "testing"

func TestConcludeDiagnosticReview(t *testing.T){
 base:=ConclusionFacts{Requests:1,NoAction:1,Requirements:1,Pending:1,Findings:1,Targeted:1,ResolutionCurrent:1,ResolutionComplete:1,RevisedEvidence:1}
 for _,tc:=range []struct{name string;facts ConclusionFacts;status string}{
  {"completion does not clear gap",base,"diagnostic_review_required"},
  {"later code wins",ConclusionFacts{Requests:1,Quiet:1,LaterCode:1,Requirements:1,Pending:1},"later_or_persistent_observations"},
  {"live persistence",ConclusionFacts{Requests:1,LivePersistent:1},"later_or_persistent_observations"},
  {"retained persistence",ConclusionFacts{Requests:1,RetainedPersistent:1},"historical_persistence_review"},
  {"missing action",ConclusionFacts{Requests:1,NoAction:1},"followup_observation_pending"},
  {"window pending",ConclusionFacts{Requests:1,ObservationPending:1},"followup_observation_pending"},
  {"quiet unverified",ConclusionFacts{Requests:1,Quiet:1,CodeAbsent:1},"bounded_observations_only"},
  {"signature gap",ConclusionFacts{Requests:1,Quiet:1,SignatureGap:1},"diagnostic_review_required"},
  {"empty",ConclusionFacts{},"no_followup_requests"},
  {"bad action partition",ConclusionFacts{Requests:1,Quiet:1,NoAction:1},"invalid_context"},
  {"bad requirements",ConclusionFacts{Requests:1,NoAction:1,Requirements:1,Supported:1,Pending:1},"invalid_context"},
  {"bad finding partition",ConclusionFacts{Requests:1,NoAction:1,Findings:1,Targeted:2},"invalid_context"},
  {"bad resolution count",ConclusionFacts{Requests:1,NoAction:1,Findings:1,Targeted:1,Omitted:1,ResolutionCurrent:1},"invalid_context"},
  {"negative count",ConclusionFacts{Requests:1,NoAction:1,CodeAbsent:-1},"invalid_context"},
 }{t.Run(tc.name,func(t *testing.T){r:=ConcludeDiagnosticReview(tc.facts);if r.Status!=tc.status||r.Summary==""||r.Limitation==""{t.Fatal(r)};if r.Status!="invalid_context"&&r.Facts!=tc.facts{t.Fatal(r)}})}
 r:=ConcludeDiagnosticReview(base);if len(r.ReviewReasons)!=3||r.ReviewReasons[0]!="targeted_reinvestigation_required"{t.Fatal(r)}
}
