package managementqueue

import "time"

const sessionHistoryWindows = 6
type completedSessionWindow struct {
 snapshot SessionAuditSnapshot
 partial bool
}

// SessionHistoryReport is trusted platform-operator telemetry only. It
// contains six completed UTC slots, oldest first; never a tenant attribution.
type SessionHistoryReport struct {
 AsOf time.Time
 Windows [sessionHistoryWindows]SessionHistoryWindow
 Trends [4]SessionTrend
 PressureIncreasing bool
 ClockRegression bool
 Limitation string
}
type SessionHistoryWindow struct {
 Start,End time.Time
 State string
 // Counts are exposed only for eligible windows.
 Admitted,RequestDenied,UnknownSession,Pressure,ProviderFailure,VerificationFailure uint64
}
type SessionTrend struct {
 Code string
 AffectedWindows int
 ConsecutiveRecent int
 Recurring bool
}

// SessionHistory returns a bounded view of completed observation windows.
// Missing, partial, empty and clock-unreliable windows break streaks.
// Current partial window is deliberately not compared with completed ones.
func(b *SessionBroker)SessionHistory() SessionHistoryReport{
 if b==nil{return (&sessionAudit{}).historyLocked(time.Time{})}
 a:=&b.audit
 a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC()
 a.advance(now)
 return a.historyLocked(now)
}
// historyLocked requires the audit mutex for a live broker.
func(a *sessionAudit)historyLocked(now time.Time) SessionHistoryReport{
 r:=SessionHistoryReport{Limitation:"Process-local completed windows only; gaps are unknown, and no trend proves a root cause or recovery."}
 codes:=[4]string{"principal_verification_failure","provider_failure","session_pressure","repeated_session_denials"}
 for i,c:=range codes{r.Trends[i].Code=c}
 if now.IsZero(){return r}
 r.AsOf=now
 r.ClockRegression=a.clockRegression
 anchor:=now.Truncate(auditWindow)
 for i:=range r.Windows{
  start:=anchor.Add(-time.Duration(sessionHistoryWindows-i)*auditWindow)
  w:=SessionHistoryWindow{Start:start,End:start.Add(auditWindow),State:"missing"}
  for _,entry:=range a.history{
   s:=entry.snapshot
   if !s.WindowStart.Equal(start)||s.WindowStart.IsZero(){continue}
   switch{
   case entry.partial:w.State="partial"
   case s.ClockRegression:w.State="clock_unreliable"
   case s.Issued==0&&s.IssueDenied==0&&s.Revoked==0&&s.RequestDenied==0&&s.UnknownSession==0&&s.Pressure==0&&s.ProviderFailure==0&&s.VerificationFailure==0&&s.LifecycleDenied==0&&s.Admitted==0:
    w.State="no_activity"
   default:
    w.State="observed"
    w.Admitted=s.Admitted;w.RequestDenied=s.RequestDenied;w.UnknownSession=s.UnknownSession
    w.Pressure=s.Pressure;w.ProviderFailure=s.ProviderFailure;w.VerificationFailure=s.VerificationFailure
   }
   break
  }
  r.Windows[i]=w
 }
 // If the clock is currently unreliable, do not derive temporal trends.
 if r.ClockRegression{return r}
 for _,w:=range r.Windows{
  affected:=[4]bool{}
  if w.State=="observed"{
   repeated:=w.RequestDenied>=10||w.UnknownSession>=10
   if !repeated{repeated=w.RequestDenied+w.UnknownSession>=10}
   affected=[4]bool{w.VerificationFailure>0,w.ProviderFailure>=3,w.Pressure>=3,repeated}
  }
  for i,yes:=range affected{
   if yes{r.Trends[i].AffectedWindows++;r.Trends[i].ConsecutiveRecent++}else{r.Trends[i].ConsecutiveRecent=0}
  }
 }
 for i:=range r.Trends{r.Trends[i].Recurring=r.Trends[i].AffectedWindows>=2}
 x,y,z:=r.Windows[sessionHistoryWindows-3],r.Windows[sessionHistoryWindows-2],r.Windows[sessionHistoryWindows-1]
 r.PressureIncreasing=x.State=="observed"&&y.State=="observed"&&z.State=="observed"&&x.Pressure<y.Pressure&&y.Pressure<z.Pressure&&z.Pressure>=3
 return r
}
