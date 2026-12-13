package restartknowledge

import (
 "testing"
 "time"
)

func TestGapReviewAge(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);requested:=n.Add(-200*time.Hour)
 for _,tc:=range []struct{name,decision,status string;hours int;offset time.Duration;prior,due bool}{
  {"pending before threshold","","pending_review",24,24*time.Hour-time.Second,false,false},
  {"pending at threshold","","pending_review",24,24*time.Hour,false,true},
  {"changed context immediately","reviewed_gap","changed_context_review",0,time.Second,true,true},
  {"followup at threshold","followup_required","followup_review",24,24*time.Hour,false,true},
  {"manual at threshold","manual_review_required","manual_review",24,24*time.Hour,false,true},
  {"deferred before threshold","deferred_review","deferred_review",72,72*time.Hour-time.Second,false,false},
  {"deferred at threshold","deferred_review","deferred_review",72,72*time.Hour,false,true},
  {"reviewed before threshold","reviewed_gap","reviewed_gap_recheck",168,168*time.Hour-time.Second,false,false},
  {"reviewed at threshold","reviewed_gap","reviewed_gap_recheck",168,168*time.Hour,false,true},
  {"future decision","reviewed_gap","invalid_context",0,-time.Second,false,false},
  {"decision before request","reviewed_gap","invalid_context",0,201*time.Hour,false,false},
  {"unknown decision","resolved","invalid_context",0,time.Hour,false,false},
 }{t.Run(tc.name,func(t *testing.T){at:=n.Add(-tc.offset);req:=requested;var current,prior *GapDispositionEvent;if tc.decision==""{req=at}else{e:=&GapDispositionEvent{Decision:tc.decision,At:at};if tc.prior{prior=e}else{current=e}};r:=AssessGapReviewAge(req,n,current,prior);if r.Status!=tc.status||r.ReviewAfterHours!=tc.hours||r.Due!=tc.due{t.Fatal(r)}})}
}
func TestGapReviewAgingCounts(t *testing.T){
 c:=GapReviewAgingCounts{PendingDue:1,ChangedContext:1,DeferredDue:1};d:=GapDecisionCounts{Total:3,Pending:2,Deferred:1,Noncurrent:1,History:2}
 if c.Due()!=3||!c.valid(d){t.Fatal(c)}
 d.Aging=c;if !validGapDecisionCounts(d){t.Fatal(d)}
 d.Aging.FollowupDue=1;if validGapDecisionCounts(d){t.Fatal("unreconciled due count")}
 d.Aging=c;var sum GapDecisionCounts;addGapDecisions(&sum,d);addGapDecisions(&sum,d);if sum.Aging.Due()!=6||sum.Total!=6{t.Fatal(sum)}
}
