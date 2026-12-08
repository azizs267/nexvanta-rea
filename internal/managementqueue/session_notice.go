package managementqueue

import "time"

const sessionNoticeLimit=64
const sessionNoticeAttempts=3
const sessionNoticeLease=30*time.Second

// SessionNotice is a privileged process-local delivery envelope. ID is unique
// only within this broker lifetime; do not use as a cross-restart key.
type SessionNotice struct{
 ID uint64
 Transition SessionAlertTransition
 State string
 Attempts int
 DueAt,LeaseUntil time.Time
}
type SessionNoticeStatus struct{
 Pending,InFlight,Dead,ReconciliationRequired int
 Capacity int
}
func(a *sessionAudit)enqueueNotices(events []SessionAlertTransition,now time.Time)bool{
 free:=0
 for _,n:=range a.notices{if n.ID==0{free++}}
 if len(events)>free||uint64(len(events))>^uint64(0)-a.noticeSequence{return false}
 for _,event:=range events{
  for i:=range a.notices{
   if a.notices[i].ID!=0{continue}
   a.noticeSequence++
   a.notices[i]=SessionNotice{ID:a.noticeSequence,Transition:event,State:"pending",DueAt:now}
   break
  }
 }
 return true
}
func retrySessionNotice(n *SessionNotice,now time.Time){
 n.LeaseUntil=time.Time{}
 if n.Attempts>=sessionNoticeAttempts{n.State="dead";n.DueAt=time.Time{};return}
 n.State="pending"
 delay:=5*time.Second
 if n.Attempts>1{delay=30*time.Second}
 n.DueAt=now.Add(delay)
}
// ClaimSessionNotice grants one outstanding lease for this broker. Oldest
// non-dead notice wins; later notices cannot overtake a pending retry.
func(b *SessionBroker)ClaimSessionNotice()(SessionNotice,bool){
 if b==nil{return SessionNotice{},false}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC();a.advance(now)
 if a.clockRegression||now.IsZero(){return SessionNotice{},false}
 a.pruneObsoleteReminders()
 var oldest *SessionNotice
 for i:=range a.notices{
  n:=&a.notices[i]
  if n.ID==0||n.State=="dead"||n.State=="reconciliation_required"{continue}
  if n.State=="in_flight"{
   if now.Before(n.LeaseUntil){return SessionNotice{},false}
   if n.Transition.Kind=="reminder"&&!a.currentReminder(n.Transition.Alert){*n=SessionNotice{};continue}
   retrySessionNotice(n,now)
   if n.State=="dead"{continue}
  }
  if oldest==nil||n.ID<oldest.ID{oldest=n}
 }
 if oldest==nil||oldest.State!="pending"||now.Before(oldest.DueAt){return SessionNotice{},false}
 oldest.Attempts++
 oldest.State="in_flight"
 oldest.LeaseUntil=now.Add(sessionNoticeLease)
 return *oldest,true
}
// FinishSessionNotice requires exact notice and attempt, within its lease.
// accepted means receiver acceptance, NOT administrator acknowledgment.
// Callers must validate the receiver response before setting accepted.
func(b *SessionBroker)FinishSessionNotice(id uint64,attempt int,accepted bool)bool{
 if b==nil||id==0{return false}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC();a.advance(now)
 if a.clockRegression||now.IsZero(){return false}
 for i:=range a.notices{
  n:=&a.notices[i]
  if n.ID!=id||n.State!="in_flight"||n.Attempts!=attempt||!now.Before(n.LeaseUntil){continue}
  if accepted{
   a.recordNoticeAcceptance(n.Transition,now)
   *n=SessionNotice{}
  }else if n.Transition.Kind=="reminder"&&!a.currentReminder(n.Transition.Alert){*n=SessionNotice{}}else{retrySessionNotice(n,now)}
  return true
 }
 return false
}
// SessionNoticeQueue provides bounded copies for privileged diagnostics.
func(b *SessionBroker)SessionNoticeQueue()([]SessionNotice,SessionNoticeStatus){
 status:=SessionNoticeStatus{Capacity:sessionNoticeLimit}
 if b==nil{return nil,status}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 var rows []SessionNotice
 for _,n:=range a.notices{
  if n.ID==0{continue}
  rows=append(rows,n)
  switch n.State{case "pending":status.Pending++;case "in_flight":status.InFlight++;case "dead":status.Dead++;case "reconciliation_required":status.ReconciliationRequired++}
 }
 return rows,status
}
// DiscardDeadSessionNotice is explicit trusted operator action. It is not
// retry or acceptance; the operator must preserve evidence externally first.
func(b *SessionBroker)DiscardDeadSessionNotice(id uint64)bool{
 if b==nil||id==0{return false}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 for i:=range a.notices{
  n:=&a.notices[i]
  if n.ID==id&&n.State=="dead"{*n=SessionNotice{};return true}
 }
 return false
}
