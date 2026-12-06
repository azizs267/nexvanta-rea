package managementqueue

import (
 "testing"
 "time"
)

func TestEvaluateSessionHealth(t *testing.T){
 start:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 now:=start.Add(time.Minute)
 s:=SessionAuditSnapshot{WindowStart:start,WindowEnd:start.Add(auditWindow)}
 if r:=EvaluateSessionHealth(s,now);r.State!="insufficient_evidence"||len(r.Findings)!=0{t.Fatal(r)}
 s.Admitted=1
 if r:=EvaluateSessionHealth(s,now);r.State!="no_threshold_crossed"||len(r.Findings)!=0{t.Fatal(r)}
 s.RequestDenied=6;s.UnknownSession=4;s.Pressure=3;s.ProviderFailure=3;s.VerificationFailure=1;s.ClockRegression=true
 r:=EvaluateSessionHealth(s,now)
 want:=[]string{"clock_regression","principal_verification_failure","provider_failure","session_pressure","repeated_session_denials"}
 if r.State!="review_required"||len(r.Findings)!=len(want){t.Fatal(r)}
 for i,f:=range r.Findings{if f.Code!=want[i]||f.PossibleCause==""||f.RecommendedAction==""||f.EvidenceConfidence==""{t.Fatal(f)}}
 if len(r.Findings[4].Evidence)!=2||r.Findings[4].Evidence[0].Count!=6{t.Fatal(r.Findings[4])}
 // Counts, rather than externally mutable derived flags, are authoritative.
 s.ClockRegression=false;s.RequestDenied=^uint64(0);s.UnknownSession=^uint64(0)
 r=EvaluateSessionHealth(s,now)
 if len(r.Findings)!=4||r.Findings[3].Code!="repeated_session_denials"{t.Fatal(r)}
}
func TestEvaluateSessionHealthInvalidWindow(t *testing.T){
 start:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 s:=SessionAuditSnapshot{WindowStart:start,WindowEnd:start.Add(auditWindow),Admitted:1,ProviderFailure:3}
 for _,now:=range []time.Time{{},start.Add(-time.Second),start.Add(auditWindow),start.Add(time.Hour)}{
  if r:=EvaluateSessionHealth(s,now);r.State!="insufficient_evidence"||len(r.Findings)!=0{t.Fatal(r)}
 }
 s.ClockRegression=true
 if r:=EvaluateSessionHealth(s,start.Add(-time.Second));r.State!="insufficient_evidence"||len(r.Findings)!=1||r.Findings[0].Code!="clock_regression"{t.Fatal(r)}
 s.ClockRegression=false;s.WindowEnd=start.Add(time.Hour)
 if r:=EvaluateSessionHealth(s,start);r.State!="insufficient_evidence"{t.Fatal(r)}
 s.WindowStart=start.Add(time.Second);s.WindowEnd=s.WindowStart.Add(auditWindow)
 if r:=EvaluateSessionHealth(s,s.WindowStart);r.State!="insufficient_evidence"{t.Fatal(r)}
 if r:=EvaluateSessionHealth(SessionAuditSnapshot{},start);r.State!="insufficient_evidence"{t.Fatal(r)}
}
func TestSessionHealthBelowThreshold(t *testing.T){
 start:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 s:=SessionAuditSnapshot{WindowStart:start,WindowEnd:start.Add(auditWindow),Admitted:1,RequestDenied:5,UnknownSession:4,Pressure:2,ProviderFailure:2,RepeatedDenials:true,ResourcePressure:true,ProviderUnhealthy:true}
 if r:=EvaluateSessionHealth(s,start);r.State!="no_threshold_crossed"||len(r.Findings)!=0{t.Fatal(r)}
}
