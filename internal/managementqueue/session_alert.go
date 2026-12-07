package managementqueue

import "time"

const sessionAlertKinds=5
var sessionAlertCodes=[sessionAlertKinds]string{"clock_regression","principal_verification_failure","provider_failure","session_pressure","repeated_session_denials"}

// SessionAlert is a process-local incident summary, not tenant data.
type SessionAlert struct{
 Code,Stage,Severity,RecommendedAction string
 OpenedAt,LastSeenAt time.Time
 Revision uint64 // broker-local; changes on escalation or reopening
 AcknowledgedAt,LastAcceptedAt time.Time
 Reminders int
}
type SessionAlertTransition struct{
 Kind string // opened, escalated, recovery_observed, reminder
 Alert SessionAlert
}
type SessionAlertReport struct{
 AsOf time.Time
 Open []SessionAlert
 Transitions []SessionAlertTransition
 QueueBlocked bool
 Limitation string
}
func alertRank(stage string)int{
 switch stage{case "emerging":return 1;case "recurring":return 2;case "active","data_quality":return 3}
 return 0
}
func alertClearCount(code string,w SessionHistoryWindow)bool{
 switch code{
 case "clock_regression":return true // observed state excludes clock-unreliable slots
 case "principal_verification_failure":return w.VerificationFailure==0
 case "provider_failure":return w.ProviderFailure==0
 case "session_pressure":return w.Pressure==0
 case "repeated_session_denials":return w.RequestDenied==0&&w.UnknownSession==0
 }
 return false
}
func alertRecovery(s SessionAuditSnapshot,h SessionHistoryReport,now time.Time,alert SessionAlert)bool{
 if s.ClockRegression||h.ClockRegression||now.IsZero()||!h.AsOf.Equal(now)||!s.WindowStart.Equal(now.UTC().Truncate(auditWindow))||!s.WindowEnd.Equal(s.WindowStart.Add(auditWindow)){return false}
 current:=SessionHistoryWindow{VerificationFailure:s.VerificationFailure,ProviderFailure:s.ProviderFailure,Pressure:s.Pressure,RequestDenied:s.RequestDenied,UnknownSession:s.UnknownSession}
 if !alertClearCount(alert.Code,current){return false}
 for i:=sessionHistoryWindows-2;i<sessionHistoryWindows;i++{
  w:=h.Windows[i]
  expected:=s.WindowStart.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow)
  if w.State!="observed"||w.Admitted==0||!w.Start.Equal(expected)||!w.End.Equal(expected.Add(auditWindow))||!w.Start.After(alert.LastSeenAt.UTC().Truncate(auditWindow))||!alertClearCount(alert.Code,w){return false}
 }
 return true
}

// PollSessionAlerts atomically evaluates and updates fixed-size lifecycle state.
// Only a trusted platform operator/scheduler may call this. It consumes
// transitions into a bounded in-memory notification queue, not durable storage.
// Calling repeatedly with unchanged evidence returns no duplicate transition.
func(b *SessionBroker)PollSessionAlerts() SessionAlertReport{
 r:=SessionAlertReport{Limitation:"Process-local poll-driven lifecycle and queue; transitions are not durable or delivered. Recovery evidence is not proof of resolution."}
 if b==nil{return r}
 a:=&b.audit
 a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC()
 a.advance(now)
 r.AsOf=now
 s,h:=a.snapshotLocked(),a.historyLocked(now)
 risk:=evaluateSessionRisk(s,h,now)
 previous:=a.alerts
 seen:=[sessionAlertKinds]bool{}
 for _,w:=range risk.Warnings{
  for i,code:=range sessionAlertCodes{
   if code!=w.Code{continue}
   seen[i]=true
   old:=&a.alerts[i]
   // The audit high-water time must not regress on clock rollback.
   observed:=a.last
   if old.Code==""{
    *old=SessionAlert{Code:code,Stage:w.Stage,Severity:w.Severity,RecommendedAction:w.RecommendedAction,OpenedAt:observed,LastSeenAt:observed,Revision:a.noticeSequence+uint64(len(r.Transitions))+1}
    r.Transitions=append(r.Transitions,SessionAlertTransition{"opened",*old})
   }else{
    if observed.After(old.LastSeenAt){old.LastSeenAt=observed}
    if alertRank(w.Stage)>alertRank(old.Stage){
     old.Stage=w.Stage;old.Severity=w.Severity;old.RecommendedAction=w.RecommendedAction
     old.Revision=a.noticeSequence+uint64(len(r.Transitions))+1
     old.AcknowledgedAt=time.Time{};old.LastAcceptedAt=time.Time{};old.Reminders=0
     r.Transitions=append(r.Transitions,SessionAlertTransition{"escalated",*old})
    }
   }
  }
 }
 for i:=range a.alerts{
  old:=&a.alerts[i]
  if old.Code==""{continue}
  if !seen[i]&&alertRecovery(s,h,now,*old){
   r.Transitions=append(r.Transitions,SessionAlertTransition{"recovery_observed",*old})
   *old=SessionAlert{}
   continue
  }
  r.Open=append(r.Open,*old)
 }
 if !a.enqueueNotices(r.Transitions,a.last){
  a.alerts=previous
  r.QueueBlocked=true
  r.Transitions=nil
  r.Open=nil
  for _,old:=range previous{if old.Code!=""{r.Open=append(r.Open,old)}}
 }else{a.pruneObsoleteReminders()}
 return r
}
