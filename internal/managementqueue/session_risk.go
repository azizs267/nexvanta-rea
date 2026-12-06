package managementqueue

import "time"

// SessionRiskReport combines an atomic current audit snapshot and completed
// history. It is for trusted platform operators, not tenant-facing endpoints.
type SessionRiskReport struct {
 AsOf time.Time
 State string
 Warnings []SessionRiskWarning
 Limitation string
}
type SessionRiskWarning struct {
 Code, Stage, Severity, RecommendedAction string
 Evidence []SessionHealthEvidence
}

// SessionEarlyWarning uses a single observation time and audit mutex to avoid
// correlating across rollover. Rules describe observed trends, not forecasts.
func(b *SessionBroker)SessionEarlyWarning() SessionRiskReport{
 if b==nil{return evaluateSessionRisk(SessionAuditSnapshot{},SessionHistoryReport{},time.Time{})}
 a:=&b.audit
 a.mu.Lock()
 now:=b.now().UTC()
 a.advance(now)
 s,h:=a.snapshotLocked(),a.historyLocked(now)
 a.mu.Unlock()
 return evaluateSessionRisk(s,h,now)
}
func cappedDenials(a,b uint64)uint64{
 if a>=10||b>=10{return 10}
 if a+b>=10{return 10}
 return a+b
}
func evaluateSessionRisk(s SessionAuditSnapshot,h SessionHistoryReport,now time.Time) SessionRiskReport{
 r:=SessionRiskReport{AsOf:now,State:"insufficient_evidence",
  Limitation:"Process-local count-based lab rules; not calibrated failure probabilities, root-cause confirmation or proof of recovery."}
 add:=func(code,stage,severity,action string, evidence ...SessionHealthEvidence){
  r.Warnings=append(r.Warnings,SessionRiskWarning{code,stage,severity,action,evidence})
 }
 current:=EvaluateSessionHealth(s,now)
 // Clock issues invalidate temporal comparisons but remain an explicit warning.
 if s.ClockRegression||h.ClockRegression{
  add("clock_regression","data_quality","high","Verify trusted time synchronization before interpreting trends.")
  r.State="review_required"
  return r
 }
 if now.IsZero()||!h.AsOf.Equal(now)||!s.WindowStart.Equal(now.UTC().Truncate(auditWindow))||!s.WindowEnd.Equal(s.WindowStart.Add(auditWindow)){
  return r
 }
 codes:=[4]string{"principal_verification_failure","provider_failure","session_pressure","repeated_session_denials"}
 actions:=[4]string{"Verify database health and trusted principal binding; never bypass verification.","Review principal pool availability and database connectivity.","Inspect lease demand, query latency and cleanup before changing limits.","Review authentication service health and authorized security telemetry."}
 severity:=[4]string{"high","high","medium","medium"}
 active:=[4]bool{}
 for _,f:=range current.Findings{
  for i,code:=range codes{
   if f.Code==code{
    active[i]=true
    add(code,"active",f.Severity,f.RecommendedAction,f.Evidence...)
   }
  }
 }
 // History warnings require a recent consecutive streak, not just old events.
 valid:=[sessionHistoryWindows]bool{}
 var counts [sessionHistoryWindows][4]uint64
 for i,w:=range h.Windows{
  expected:=s.WindowStart.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow)
  if w.State!="observed"||!w.Start.Equal(expected)||!w.End.Equal(expected.Add(auditWindow)){continue}
  valid[i]=true
  counts[i]=[4]uint64{w.VerificationFailure,w.ProviderFailure,w.Pressure,cappedDenials(w.RequestDenied,w.UnknownSession)}
 }
 thresholds:=[4]uint64{1,3,3,10}
 n:=sessionHistoryWindows
 for i,code:=range codes{
  if active[i]{continue}
  streak:=0
  for j:=n-1;j>=0&&valid[j]&&counts[j][i]>=thresholds[i];j--{streak++}
  if streak>=2{
   add(code,"recurring",severity[i],actions[i],SessionHealthEvidence{"consecutive_completed_windows",uint64(streak)})
   continue
  }
  // An emerging signal requires three adjacent observed completed windows
  // and a strictly rising count that remains below the active threshold.
  // Denial counts are capped at the threshold only for safe comparisons.
  if i>0&&valid[n-3]&&valid[n-2]&&valid[n-1]{
   x,y,z:=counts[n-3][i],counts[n-2][i],counts[n-1][i]
   near:=thresholds[i]-1
   if i==3{near=5}
   if x<y&&y<z&&z>=near&&z<thresholds[i]{
    add(code,"emerging","medium",actions[i],SessionHealthEvidence{"oldest_count",x},SessionHealthEvidence{"middle_count",y},SessionHealthEvidence{"latest_count",z})
   }
  }
 }
 if len(r.Warnings)>0{r.State="review_required";return r}
 if current.State=="no_threshold_crossed"&&valid[n-1]&&valid[n-2]&&valid[n-3]{
  r.State="no_rule_triggered"
 }
 return r
}
