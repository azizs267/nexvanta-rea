package managementqueue

import "time"

const sessionReminderLimit=2
const sessionFirstReminder=15*time.Minute
const sessionNextReminder=45*time.Minute

// All methods on sessionAudit below require its mutex.
func(a *sessionAudit)findAlert(code string,revision uint64)*SessionAlert{
 if revision==0{return nil}
 for i:=range a.alerts{
  x:=&a.alerts[i]
  if x.Code==code&&x.Revision==revision{return x}
 }
 return nil
}
func(a *sessionAudit)currentReminder(x SessionAlert)bool{
 current:=a.findAlert(x.Code,x.Revision)
 return current!=nil&&current.AcknowledgedAt.IsZero()
}
func(a *sessionAudit)pruneObsoleteReminders(){
 for i:=range a.notices{
  n:=&a.notices[i]
  if n.ID!=0&&n.State=="pending"&&n.Transition.Kind=="reminder"&&!a.currentReminder(n.Transition.Alert){*n=SessionNotice{}}
 }
}
func(a *sessionAudit)recordNoticeAcceptance(t SessionAlertTransition,now time.Time){
 switch t.Kind{case "opened","escalated","reminder":default:return}
 if x:=a.findAlert(t.Alert.Code,t.Alert.Revision);x!=nil{x.LastAcceptedAt=now}
}

// AcknowledgeSessionAlert is an internal trusted-operator action, not an
// authentication or authorization endpoint. The caller must establish operator
// identity and permission separately. Acknowledgment is not remediation.
func(b *SessionBroker)AcknowledgeSessionAlert(code string,revision uint64)bool{
 if b==nil||revision==0{return false}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC();a.advance(now)
 if a.clockRegression||now.IsZero(){return false}
 x:=a.findAlert(code,revision)
 if x==nil{return false}
 if x.AcknowledgedAt.IsZero(){x.AcknowledgedAt=now}
 a.pruneObsoleteReminders()
 return true
}
type SessionReminderResult struct{
 Enqueued int
 QueueBlocked bool
}
// EnqueueSessionReminders is an explicit trusted scheduler poll. It must be
// called after PollSessionAlerts, which refreshes current lifecycle evidence.
// Reminders require current matching warning evidence and receiver acceptance
// of the preceding stage notice/reminder. No inference from inactivity.
func(b *SessionBroker)EnqueueSessionReminders()SessionReminderResult{
 var result SessionReminderResult
 if b==nil{return result}
 a:=&b.audit;a.mu.Lock();defer a.mu.Unlock()
 now:=b.now().UTC();a.advance(now)
 if a.clockRegression||now.IsZero(){return result}
 a.pruneObsoleteReminders()
 risk:=evaluateSessionRisk(a.snapshotLocked(),a.historyLocked(now),now)
 for i:=range a.alerts{
  x:=&a.alerts[i]
  if x.Code==""||x.Revision==0||!x.AcknowledgedAt.IsZero()||x.LastAcceptedAt.IsZero()||x.Reminders>=sessionReminderLimit{continue}
  matches:=false
  for _,w:=range risk.Warnings{if w.Code==x.Code&&w.Stage==x.Stage{matches=true;break}}
  if !matches{continue}
  delay:=sessionFirstReminder
  if x.Reminders>0{delay=sessionNextReminder}
  if now.Before(x.LastAcceptedAt.Add(delay)){continue}
  next:=*x
  next.Reminders++
  next.LastAcceptedAt=time.Time{}
  if !a.enqueueNotices([]SessionAlertTransition{{Kind:"reminder",Alert:next}},now){result.QueueBlocked=true;continue}
  *x=next
  result.Enqueued++
 }
 return result
}
