package managementqueue

import "time"

// SessionHealthReport is privileged, process-wide diagnostic guidance, not
// tenant data or an authorization decision. A finding identifies an observed
// symptom and a hypothesis; it does not establish a root cause.
type SessionHealthReport struct {
 WindowStart, WindowEnd time.Time
 State string
 Findings []SessionHealthFinding
 Limitation string
}
type SessionHealthFinding struct {
 Code, Severity, EvidenceConfidence string
 Evidence []SessionHealthEvidence
 PossibleCause, RecommendedAction string
}
type SessionHealthEvidence struct {
 Metric string
 Count uint64
}

// EvaluateSessionHealth evaluates a trusted snapshot at an explicit time.
// No network, database, AI calls, side effects or unbounded input/output.
func EvaluateSessionHealth(s SessionAuditSnapshot, now time.Time) SessionHealthReport {
 r:=SessionHealthReport{
  WindowStart:s.WindowStart,WindowEnd:s.WindowEnd,
  State:"insufficient_evidence",
  Limitation:"Process-local partial five-minute window; no tenant attribution, historical trend, or confirmed root cause.",
 }
 add:=func(code,severity,confidence,cause,action string,evidence ...SessionHealthEvidence){
  r.Findings=append(r.Findings,SessionHealthFinding{
   Code:code,Severity:severity,EvidenceConfidence:confidence,Evidence:evidence,
   PossibleCause:cause,RecommendedAction:action,
  })
 }
 if s.ClockRegression {
  add("clock_regression","high","observed_flag","System or process clock moved backwards; the observation window may be unreliable.","Check trusted time synchronization and clock-change logs before interpreting session timing.")
 }
 if s.WindowStart.IsZero()||s.WindowEnd.IsZero()||!s.WindowEnd.Equal(s.WindowStart.Add(auditWindow))||
  !s.WindowStart.Equal(s.WindowStart.UTC().Truncate(auditWindow))||now.IsZero()||now.Before(s.WindowStart)||!now.Before(s.WindowEnd){
  r.Limitation+=" Missing, invalid, future or expired observation window; obtain a fresh snapshot."
  return r
 }
 if s.VerificationFailure>0 {
  add("principal_verification_failure","high","observed_count","Database availability, principal mapping or authorization may be incorrect.","Review database health and trusted login-to-tenant mapping; do not bypass identity verification.",SessionHealthEvidence{"verification_failure",s.VerificationFailure})
 }
 if s.ProviderFailure>=3 {
  add("provider_failure","high","observed_count","Principal pool provisioning or connectivity may be degraded.","Check pool availability, database connectivity and credential provisioning through trusted operator tools.",SessionHealthEvidence{"provider_failure",s.ProviderFailure})
 }
 if s.Pressure>=3 {
  add("session_pressure","medium","observed_count","Concurrent lease demand or slow cleanup may be exhausting admission capacity.","Review outstanding lease utilization, query latency and cleanup; do not raise limits without load evidence.",SessionHealthEvidence{"pressure",s.Pressure})
 }
 repeated:=s.RequestDenied>=10||s.UnknownSession>=10
 if !repeated { repeated=s.RequestDenied+s.UnknownSession>=10 }
 if repeated {
  add("repeated_session_denials","medium","observed_count","Expired sessions, invalid requests, client misconfiguration or suspicious activity may contribute.","Review authentication service health and authorized security telemetry; do not attribute an attack from counts alone.",SessionHealthEvidence{"request_denied",s.RequestDenied},SessionHealthEvidence{"unknown_session",s.UnknownSession})
 }
 if len(r.Findings)>0 {r.State="review_required";return r}
 // An empty window is not evidence of a functioning session service.
 if s.Admitted==0 {
  r.Limitation+=" No successful admissions observed."
  return r
 }
 r.State="no_threshold_crossed"
 r.Limitation+=" No configured review threshold crossed; this is not proof of health."
 return r
}
