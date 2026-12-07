package managementqueue

import (
 "sync"
 "time"
)

// Fixed-size, process-local, identity-free counters. No events, labels,
// cookies, token digests, database names, request addresses or errors retained.
const auditWindow = 5*time.Minute
type auditKind uint8
const (
 auditIssued auditKind = iota
 auditIssueDenied
 auditRevoked
 auditRequestDenied
 auditUnknownSession
 auditPressure
 auditProviderFailure
 auditVerificationFailure
 auditLifecycleDenied
 auditAdmitted
 auditKindCount
)
type sessionAudit struct {
 mu sync.Mutex
 start,last time.Time
 initialized bool
 clockRegression bool
 counts [auditKindCount]uint64
 initialWindow bool
 history [sessionHistoryWindows]completedSessionWindow
 historyNext int
 alerts [sessionAlertKinds]SessionAlert
 notices [sessionNoticeLimit]SessionNotice
 noticeSequence uint64
}

// SessionAuditSnapshot is privileged process-wide operational telemetry.
// It must NOT be returned by a tenant-scoped dashboard or public endpoint.
type SessionAuditSnapshot struct {
 WindowStart,WindowEnd time.Time
 Issued,IssueDenied,Revoked,RequestDenied,UnknownSession uint64
 Pressure,ProviderFailure,VerificationFailure,LifecycleDenied,Admitted uint64
 RepeatedDenials,ResourcePressure,ProviderUnhealthy,VerificationWarning,ClockRegression bool
}
func(a *sessionAudit)advance(now time.Time){
 now=now.UTC()
 if a.initialized&&now.Before(a.last){
  a.clockRegression=true
  return
 }
 if !a.initialized||!now.Before(a.start.Add(auditWindow)){
  if a.initialized {
   a.history[a.historyNext]=completedSessionWindow{snapshot:a.snapshotLocked(),partial:a.initialWindow}
   a.historyNext=(a.historyNext+1)%sessionHistoryWindows
   a.initialWindow=false
  } else {a.initialWindow=true}
  a.start=now.Truncate(auditWindow)
  a.counts=[auditKindCount]uint64{}
  a.clockRegression=false
  a.initialized=true
 }
 a.last=now
}
func(b *SessionBroker)observe(k auditKind){
 a:=&b.audit
 a.mu.Lock();defer a.mu.Unlock()
 a.advance(b.now())
 if a.counts[k]!=^uint64(0){a.counts[k]++}
}
// AuditSnapshot has no side effects on admission, and uses the same fixed
// UTC window as observations. Only trusted platform operators may consume it.
// Thresholds indicate review, not proof of compromise or a tenant attribution.
func(b *SessionBroker)AuditSnapshot() SessionAuditSnapshot{
 if b==nil{return SessionAuditSnapshot{}}
 a:=&b.audit
 a.mu.Lock();defer a.mu.Unlock()
 a.advance(b.now())
 return a.snapshotLocked()
}
// snapshotLocked requires the audit mutex.
func(a *sessionAudit)snapshotLocked() SessionAuditSnapshot{
 c:=a.counts
 // Compare without overflow, including saturated counters.
 repeated:=c[auditRequestDenied]>=10||c[auditUnknownSession]>=10
 if !repeated{repeated=c[auditRequestDenied]+c[auditUnknownSession]>=10}
 return SessionAuditSnapshot{
  WindowStart:a.start,WindowEnd:a.start.Add(auditWindow),
  Issued:c[auditIssued],IssueDenied:c[auditIssueDenied],Revoked:c[auditRevoked],
  RequestDenied:c[auditRequestDenied],UnknownSession:c[auditUnknownSession],
  Pressure:c[auditPressure],ProviderFailure:c[auditProviderFailure],
  VerificationFailure:c[auditVerificationFailure],LifecycleDenied:c[auditLifecycleDenied],
  Admitted:c[auditAdmitted],RepeatedDenials:repeated,ResourcePressure:c[auditPressure]>=3,
  ProviderUnhealthy:c[auditProviderFailure]>=3,VerificationWarning:c[auditVerificationFailure]>0,
  ClockRegression:a.clockRegression,
 }
}
