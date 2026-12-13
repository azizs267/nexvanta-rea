package main

import (
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

// Caller has already validated the task lifecycle and endpoint identity.
func makeReviewedFeedback(t MaintenanceTask, attempts []MaintenanceAttemptSummary, signals []EarlyWarningSignal, now time.Time)*restartknowledge.DiagnosticFeedback{
 rows:=make([]restartknowledge.ReviewedAttempt,0,len(attempts))
 for _,a:=range attempts{
  rows=append(rows,restartknowledge.ReviewedAttempt{Revision:a.ActionRevision,ActionAt:a.ActionAt,ReviewedAt:a.ReviewedAt,Disposition:a.Disposition,Outcome:a.Outcome})
 }
 var latest *time.Time
 for _,s:=range signals{
  if s.Rule!=t.Opening.Rule||s.SourceClass!=t.Opening.SourceClass{continue}
  if latest==nil||s.At.After(*latest){v:=s.At;latest=&v}
 }
 out:=restartknowledge.ReviewFeedback(true,rows,latest,now)
 return &out
}
