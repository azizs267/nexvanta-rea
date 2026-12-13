package restartknowledge

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestExecutionHistory(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 a,c:=appendAssignment(nil,AssignmentRequest{0,"assign",id,2,"refresh_system",strings.Repeat("a",64),"team-1"},n,n);if c!=200{t.Fatal(c)}
 in:=ExecutionRequest{0,1,"start",""};h,c:=appendExecution(nil,a,in,n,n);if c!=200{t.Fatal(c)}
 for _,tc:=range []struct{name string;in ExecutionRequest;want int}{
  {"stale revision",in,409},
  {"duplicate start",ExecutionRequest{1,1,"start",""},409},
  {"completion before finding",ExecutionRequest{1,1,"report_review_complete",""},409},
  {"unknown assignment",ExecutionRequest{1,2,"start",""},409},
  {"invalid finding",ExecutionRequest{1,1,"report_finding","fixed"},422},
  {"invalid action",ExecutionRequest{1,1,"execute",""},422},
 }{t.Run(tc.name,func(t *testing.T){v,c:=appendExecution(h,a,tc.in,n,n);if c!=tc.want||len(v)!=1{t.Fatal(c,v)}})}
 h,c=appendExecution(h,a,ExecutionRequest{1,1,"report_finding","association_conflict"},n,n);if c!=200{t.Fatal(c)}
 if _,c=appendExecution(h,a,ExecutionRequest{2,1,"report_review_complete",""},n,n);c!=409{t.Fatal(c)}
 h,c=appendExecution(h,a,ExecutionRequest{2,1,"report_finding","evidence_reviewed"},n,n);if c!=200{t.Fatal(c)}
 h,c=appendExecution(h,a,ExecutionRequest{3,1,"report_review_complete",""},n,n);if c!=200{t.Fatal(c)}
 if _,c=appendExecution(h,a,ExecutionRequest{4,1,"report_finding","evidence_gap"},n,n);c!=409{t.Fatal(c)}
 a,c=appendAssignment(a,AssignmentRequest{1,"assign",id,2,"refresh_system",strings.Repeat("a",64),"team-2"},n,n);if c!=200{t.Fatal(c)}
 if _,c=appendExecution(h,a,ExecutionRequest{4,1,"start",""},n,n);c!=409{t.Fatal(c)}
 h,c=appendExecution(h,a,ExecutionRequest{4,2,"start",""},n,n);if c!=200{t.Fatal(c)}
 raw,_:=json.Marshal(h);var restored []ExecutionEvent;if json.Unmarshal(raw,&restored)!=nil{t.Fatal("round trip")}
 p,ok:=replayExecution(restored,a,n,n);if !ok||p[1].Stage!="review_complete_reported"||p[2].Stage!="started"{t.Fatal(p,ok)}
 restored[0].AssignmentHistoryRevision=2;if _,ok=replayExecution(restored,a,n,n);ok{t.Fatal("tampered prefix")}
}
