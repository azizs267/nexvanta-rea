package restartknowledge

import (
 "encoding/json"
 "testing"
 "time"
)

func TestEndpointDiagnosticSummaries(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC)
 a:=EndpointReportFacts{"00000000-0000-0000-0000-000000000001",2,n.Add(-time.Hour),ConclusionFacts{Requests:1,NoAction:1,Requirements:1,Pending:1,Findings:1,Targeted:1,ResolutionCurrent:1,ResolutionComplete:1}}
 b:=EndpointReportFacts{"00000000-0000-0000-0000-000000000002",3,n,ConclusionFacts{Requests:1,LivePersistent:1,LaterCode:1}}
 total:=ConclusionFacts{Findings:1,Historical:1};addReportFacts(&total,a.Facts);addReportFacts(&total,b.Facts)
 rows,ok:=BuildEndpointDiagnosticSummaries(total,[]EndpointReportFacts{a,b},n)
 if !ok||len(rows)!=2||rows[0].Device!=b.Device||rows[0].Conclusion.Status!="later_or_persistent_observations"||rows[1].Conclusion.Facts.Targeted!=1||rows[1].Conclusion.Status!="diagnostic_review_required"||len(rows[1].Directions)!=3{t.Fatal(rows,ok)}
 for _,row:=range rows{for _,d:=range row.Directions{if d.Check==""{t.Fatal(d)}}}
 rev,ok:=BuildEndpointDiagnosticSummaries(total,[]EndpointReportFacts{b,a},n);x,_:=json.Marshal(rows);y,_:=json.Marshal(rev);if !ok||string(x)!=string(y){t.Fatal(string(x),string(y))}
 for _,tc:=range []struct{name string;change func(*EndpointReportFacts)}{
  {"duplicate endpoint",func(v *EndpointReportFacts){v.Device=b.Device}},
  {"duplicate revision",func(v *EndpointReportFacts){v.RequestRevision=b.RequestRevision}},
  {"invalid device",func(v *EndpointReportFacts){v.Device="unknown"}},
  {"future request",func(v *EndpointReportFacts){v.RequestedAt=n.Add(time.Second)}},
  {"bad revision",func(v *EndpointReportFacts){v.RequestRevision=1}},
  {"mismatched facts",func(v *EndpointReportFacts){v.Facts.Requirements++;v.Facts.Pending++}},
  {"historical attribution",func(v *EndpointReportFacts){v.Facts.Findings++;v.Facts.Historical++}},
  {"bad request count",func(v *EndpointReportFacts){v.Facts.Requests=2}},
 }{t.Run(tc.name,func(t *testing.T){v:=a;tc.change(&v);if rows,ok:=BuildEndpointDiagnosticSummaries(total,[]EndpointReportFacts{v,b},n);ok||rows!=nil{t.Fatal(rows,ok)}})}
 if rows,ok:=BuildEndpointDiagnosticSummaries(total,[]EndpointReportFacts{a},n);ok||rows!=nil{t.Fatal(rows,ok)}
 if rows,ok:=BuildEndpointDiagnosticSummaries(ConclusionFacts{},nil,n);!ok||len(rows)!=0{t.Fatal(rows,ok)}
}
