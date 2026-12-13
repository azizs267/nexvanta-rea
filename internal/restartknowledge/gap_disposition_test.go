package restartknowledge

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestGapDispositionLifecycle(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC)
 target:=GapDispositionTarget{"00000000-0000-0000-0000-000000000001",2,"system_marker_time",strings.Repeat("a",64)}
 in:=GapDispositionRequest{0,target,"followup_required"}
 h,c:=appendGapDisposition(nil,[]GapDispositionTarget{target},in,n,n);if c!=200{t.Fatal(c)}
 for _,tc:=range []struct{name string;change func(*GapDispositionRequest);want int}{
  {"stale revision",func(*GapDispositionRequest){},409},
  {"duplicate decision",func(v *GapDispositionRequest){v.ExpectedRevision=1},409},
  {"stale context",func(v *GapDispositionRequest){v.ExpectedRevision=1;v.Context=strings.Repeat("b",64)},409},
  {"wrong request",func(v *GapDispositionRequest){v.ExpectedRevision=1;v.RequestRevision=3},409},
  {"invalid kind",func(v *GapDispositionRequest){v.Kind="execute"},422},
  {"invalid decision",func(v *GapDispositionRequest){v.Decision="resolved"},422},
 }{t.Run(tc.name,func(t *testing.T){v:=in;tc.change(&v);got,c:=appendGapDisposition(h,[]GapDispositionTarget{target},v,n,n);if c!=tc.want||len(got)!=1{t.Fatal(c,got)}})}
 newer:=target;newer.Context=strings.Repeat("b",64)
 next,c:=appendGapDisposition(h,[]GapDispositionTarget{newer},GapDispositionRequest{1,newer,"followup_required"},n,n);if c!=200||len(h)!=1{t.Fatal(c,next)}
 raw,_:=json.Marshal(next);var restored []GapDispositionEvent;if json.Unmarshal(raw,&restored)!=nil{t.Fatal("round trip")}
 p,ok:=replayGapDispositions(restored,n,n);if !ok||p[target.key()].Context!=newer.Context{t.Fatal(p,ok)}
 restored[1].Context=target.Context;if _,ok=replayGapDispositions(restored,n,n);ok{t.Fatal("duplicate replay")}
}
func TestGapDispositionFingerprint(t *testing.T){
 row:=HypothesisGapReview{Source:"native",Code:159,Device:"00000000-0000-0000-0000-000000000001",RequestRevision:2,Kind:"review_coverage"}
 a:=gapDispositionFingerprint(row,[]int{1});if len(a)!=64||a!=gapDispositionFingerprint(row,[]int{1})||a==gapDispositionFingerprint(row,[]int{2}){t.Fatal(a)}
 row.Code=292;if a==gapDispositionFingerprint(row,[]int{1}){t.Fatal("code not bound")}
}
