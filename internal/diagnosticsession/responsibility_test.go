package diagnosticsession

import ("testing";"time")

func TestResponsibilityHandoverAndNotice(t *testing.T){
 l,s,n:=operationsFixture(t);now:=n.Add(time.Hour)
 l,s,e:=QueueCaseNotice(l,1,s.Revision,"ownership",now);if e!=nil{t.Fatal(e)}
 now=now.Add(time.Second)
 l,s,e=ApplyCaseOperation(l,1,CaseOperation{s.Revision,"assign","ops",""},now);if e!=nil{t.Fatal(e)}
 now=now.Add(time.Second)
 if _,_,e=ApplyResponsibility(l,1,ResponsibilityRequest{s.Revision,"owner_accepted","other"},now);e==nil{t.Fatal("wrong owner")}
 l,s,e=ApplyResponsibility(l,1,ResponsibilityRequest{s.Revision,"owner_accepted","ops"},now);if e!=nil{t.Fatal(e)}
 now=now.Add(time.Second)
 l,s,e=ApplyResponsibility(l,1,ResponsibilityRequest{s.Revision,"notice_acknowledged","ownership"},now);if e!=nil{t.Fatal(e)}
 if r:=ReviewResponsibility(s);!r.OwnerAccepted||r.Unacknowledged!=0{t.Fatal(r)}
 now=now.Add(time.Second)
 if _,_,e=ApplyResponsibility(l,1,ResponsibilityRequest{s.Revision,"notice_acknowledged","ownership"},now);e==nil{t.Fatal("duplicate")}
 old:=l;l,s,e=ApplyCaseOperation(l,1,CaseOperation{s.Revision,"assign","other",""},now);if e!=nil{t.Fatal(e)}
 if ReviewResponsibility(s).OwnerAccepted||!ReviewResponsibility(old.Sessions[0]).OwnerAccepted{t.Fatal("handover acceptance carried forward")}
}
func TestReviewedClosure(t *testing.T){
 l,s,n:=operationsFixture(t);now:=n.Add(time.Second)
 l,s,e:=ApplyCaseOperation(l,1,CaseOperation{s.Revision,"assign","ops",""},now);if e!=nil{t.Fatal(e)}
 now=now.Add(time.Second);l,s,e=ApplyResponsibility(l,1,ResponsibilityRequest{s.Revision,"owner_accepted","ops"},now);if e!=nil{t.Fatal(e)}
 recovery:=now.Add(time.Second);c:=fixture(recovery.Add(time.Second))
 l,s,e=Apply(l,1,Change{s.Revision,"capture",""},&c,c.At);if e!=nil{t.Fatal(e)}
 l,s,e=RecordAssessment(l,1,AssessmentRequest{s.Revision,"unknown","Cause remains unknown"},c.At.Add(time.Second));if e!=nil{t.Fatal(e)}
 proof:=ClosureEvidence{RecoveredAt:recovery,LastFinished:recovery,CaptureAt:c.At,ReviewedAt:s.UpdatedAt.Add(time.Second)}
 bad:=proof;bad.LastFinished=bad.ReviewedAt.Add(-3*time.Minute)
 if _,_,e=CloseReviewedCase(l,1,s.Revision,bad);e==nil{t.Fatal("stale observation")}
 old:=l;l,s,e=CloseReviewedCase(l,1,s.Revision,proof);if e!=nil||s.ClosedAt==nil||s.Case.Closure==nil||old.Sessions[0].Case.Closure!=nil||!Validate(l,proof.ReviewedAt){t.Fatal(s,e)}
}
