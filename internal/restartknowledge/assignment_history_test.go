package restartknowledge

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestAssignmentHistory(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC)
 id:="00000000-0000-0000-0000-000000000001"
 in:=AssignmentRequest{0,"assign",id,2,"refresh_system",strings.Repeat("a",64),"team-1"}
 h,c:=appendAssignment(nil,in,n,n);if c!=200||len(h)!=1{t.Fatal(c,h)}
 for _,tc:=range []struct{name string;change func(*AssignmentRequest);want int}{
  {"stale revision",func(*AssignmentRequest){},409},
  {"duplicate assignment",func(v *AssignmentRequest){v.ExpectedRevision=1},409},
  {"wrong release owner",func(v *AssignmentRequest){v.ExpectedRevision=1;v.Action="release";v.Owner="team-2"},409},
  {"wrong release context",func(v *AssignmentRequest){v.ExpectedRevision=1;v.Action="release";v.Context=strings.Repeat("b",64)},409},
  {"invalid context",func(v *AssignmentRequest){v.Context="bad"},422},
  {"invalid action",func(v *AssignmentRequest){v.Action="execute"},422},
 }{t.Run(tc.name,func(t *testing.T){v:=in;tc.change(&v);got,c:=appendAssignment(h,v,n,n);if c!=tc.want||len(got)!=1{t.Fatal(c,got)}})}
 in.ExpectedRevision=1;in.Owner="team-2"
 next,c:=appendAssignment(h,in,n,n);if c!=200||h[0].Owner!="team-1"{t.Fatal(c,next)}
 in.ExpectedRevision=2;in.Action="release"
 next,c=appendAssignment(next,in,n,n);if c!=200{t.Fatal(c)}
 raw,e:=json.Marshal(next);if e!=nil{t.Fatal(e)};var restored []AssignmentEvent
 if json.Unmarshal(raw,&restored)!=nil{t.Fatal("round trip")}
 active,ok:=replayAssignments(restored,n,n);if !ok||len(active)!=0{t.Fatal(active,ok)}
 restored[2].Owner="team-1";if _,ok:=replayAssignments(restored,n,n);ok{t.Fatal("tampered release")}
}
