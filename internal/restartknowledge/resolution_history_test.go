package restartknowledge

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestResolutionHistory(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC)
 target:=ResolutionTarget{1,2,strings.Repeat("a",64)}
 targets:=[]ResolutionTarget{target}
 in:=ResolutionRequest{0,target,"start",""}
 h,c:=appendResolution(nil,targets,in,n,n);if c!=200||len(h)!=1{t.Fatal(c,h)}
 for _,tc:=range []struct{name string;change func(*ResolutionRequest);want int}{
  {"stale revision",func(*ResolutionRequest){},409},
  {"duplicate start",func(v *ResolutionRequest){v.ExpectedRevision=1},409},
  {"stale context",func(v *ResolutionRequest){v.ExpectedRevision=1;v.Context=strings.Repeat("b",64)},409},
  {"wrong finding revision",func(v *ResolutionRequest){v.ExpectedRevision=1;v.FindingRevision=3},409},
  {"early completion",func(v *ResolutionRequest){v.ExpectedRevision=1;v.Action="report_review_complete"},409},
  {"invalid finding",func(v *ResolutionRequest){v.ExpectedRevision=1;v.Action="report_finding";v.Finding="fixed"},422},
 }{t.Run(tc.name,func(t *testing.T){v:=in;tc.change(&v);got,c:=appendResolution(h,targets,v,n,n);if c!=tc.want||len(got)!=1{t.Fatal(c,got)}})}
 h,c=appendResolution(h,targets,ResolutionRequest{1,target,"report_finding","association_conflict"},n,n);if c!=200{t.Fatal(c)}
 if _,c=appendResolution(h,targets,ResolutionRequest{2,target,"report_review_complete",""},n,n);c!=409{t.Fatal(c)}
 h,c=appendResolution(h,targets,ResolutionRequest{2,target,"report_finding","evidence_reviewed"},n,n);if c!=200{t.Fatal(c)}
 h,c=appendResolution(h,targets,ResolutionRequest{3,target,"report_review_complete",""},n,n);if c!=200{t.Fatal(c)}
 newer:=target;newer.Context=strings.Repeat("c",64)
 if _,c=appendResolution(h,[]ResolutionTarget{newer},ResolutionRequest{4,target,"report_finding","evidence_gap"},n,n);c!=409{t.Fatal(c)}
 next,c:=appendResolution(h,[]ResolutionTarget{newer},ResolutionRequest{4,newer,"start",""},n,n);if c!=200||len(h)!=4{t.Fatal(c,next)}
 raw,_:=json.Marshal(next);var restored []ResolutionEvent;if json.Unmarshal(raw,&restored)!=nil{t.Fatal("round trip")}
 p,ok:=replayResolution(restored,n,n);if !ok||p[1].Stage!="started"||p[1].Context!=newer.Context{t.Fatal(p,ok)}
 restored[3].Finding="fixed";if _,ok=replayResolution(restored,n,n);ok{t.Fatal("tampered history")}
}
