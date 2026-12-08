package managementqueue

import (
 "context"
 "errors"
 "sync"
 "time"
)

const platformWorkerInterval=time.Second
const platformWorkerTimeout=10*time.Second

type PlatformWorkerHealth struct{
 Running bool
 Polls,Accepted,ReceiptReplays,Errors uint64
 LastPoll,LastSuccess time.Time
 LastOutcome string
}
type platformWorkerStep func(context.Context)(PlatformLabStep,error)

// PlatformLabWorker is a caller-owned, single-loop worker over committed
// database notices only. No broker publishing or implicit goroutine starts.
type PlatformLabWorker struct{
 mu sync.Mutex
 health PlatformWorkerHealth
 step platformWorkerStep
}
func NewPlatformLabWorker(r *PlatformLabRuntime)(*PlatformLabWorker,error){
 if r==nil{return nil,errors.New("runtime unavailable")}
 return &PlatformLabWorker{step:r.RunOnce},nil
}
func(w *PlatformLabWorker)Health()PlatformWorkerHealth{
 if w==nil{return PlatformWorkerHealth{}}
 w.mu.Lock();defer w.mu.Unlock()
 return w.health
}
func(w *PlatformLabWorker)poll(ctx context.Context){
 attempt,cancel:=context.WithTimeout(ctx,platformWorkerTimeout)
 result,e:=w.step(attempt)
 cancel()
 now:=time.Now().UTC()
 w.mu.Lock();defer w.mu.Unlock()
 h:=&w.health
 gatewayInc(&h.Polls);h.LastPoll=now
 if e!=nil{gatewayInc(&h.Errors);h.LastOutcome="error";return}
 h.LastSuccess=now
 h.LastOutcome="idle_or_blocked"
 if result.Accepted{gatewayInc(&h.Accepted);h.LastOutcome="accepted"}
 if result.ReceiptReplayed{gatewayInc(&h.ReceiptReplays)}
}
// Run blocks until caller context cancellation. Polls are serial and
// paced; a failed step never creates a tight loop. No external notifications.
func(w *PlatformLabWorker)Run(ctx context.Context)error{
 if w==nil||w.step==nil||ctx==nil{return errors.New("worker unavailable")}
 w.mu.Lock()
 if w.health.Running{w.mu.Unlock();return errors.New("worker already running")}
 w.health.Running=true
 w.mu.Unlock()
 defer func(){w.mu.Lock();w.health.Running=false;w.mu.Unlock()}()
 for{
  if e:=ctx.Err();e!=nil{return e}
  w.poll(ctx)
  timer:=time.NewTimer(platformWorkerInterval)
  select{
  case <-ctx.Done():timer.Stop();return ctx.Err()
  case <-timer.C:
  }
 }
}
