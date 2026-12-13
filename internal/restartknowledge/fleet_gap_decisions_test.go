package restartknowledge

import (
 "encoding/json"
 "testing"
)

func TestFleetGapDecisionMonitoring(t *testing.T){
 gaps:=FleetHypothesisGaps{Status:"review_available",Queue:&HypothesisGapQueue{Total:82},Workspaces:[]HypothesisGapWorkspace{{Source:"native",Code:159,Opportunities:80,HypothesisGapCounts:HypothesisGapCounts{Requests:20}},{Source:"synthetic",Code:159,Opportunities:2,HypothesisGapCounts:HypothesisGapCounts{Requests:2}}}}
 a:=GapDecisionWorkspace{"native",159,GapDecisionCounts{Total:80,Pending:70,Reviewed:3,Followup:2,Manual:1,Deferred:4,Noncurrent:5,History:18,Omitted:16}}
 b:=GapDecisionWorkspace{"synthetic",159,GapDecisionCounts{Total:2,Pending:1,Deferred:1,History:1}}
 rows:=[]GapDecisionWorkspace{a,b}
 r:=SummarizeFleetGapDecisions(gaps,rows)
 if r.Status!="review_available"||r.Total!=82||r.Pending!=71||r.current()!=11||r.Deferred!=5||r.Noncurrent!=5||r.History!=19||r.Omitted!=16||len(r.Sources)!=2||r.Sources[0].Total!=80{t.Fatal(r)}
 x,_:=json.Marshal(r);y,_:=json.Marshal(SummarizeFleetGapDecisions(gaps,[]GapDecisionWorkspace{b,a}));if string(x)!=string(y){t.Fatal(string(x),string(y))}
 for _,tc:=range []struct{name string;change func(*GapDecisionWorkspace)}{
  {"wrong source",func(v *GapDecisionWorkspace){v.Source="synthetic"}},
  {"wrong code",func(v *GapDecisionWorkspace){v.Code=292}},
  {"bad partition",func(v *GapDecisionWorkspace){v.Pending++}},
  {"negative count",func(v *GapDecisionWorkspace){v.Manual=-1}},
  {"history too small",func(v *GapDecisionWorkspace){v.History=14}},
  {"history overflow",func(v *GapDecisionWorkspace){v.History=385}},
  {"omitted mismatch",func(v *GapDecisionWorkspace){v.Omitted--}},
  {"queue mismatch",func(v *GapDecisionWorkspace){v.Total++;v.Pending++;v.Omitted++}},
 }{t.Run(tc.name,func(t *testing.T){v:=a;tc.change(&v);got:=SummarizeFleetGapDecisions(gaps,[]GapDecisionWorkspace{v,b});if got.Status!="invalid_workspace_context"||got.Total!=0||len(got.Workspaces)!=0{t.Fatal(got)}})}
 if v:=SummarizeFleetGapDecisions(gaps,[]GapDecisionWorkspace{a});v.Status!="invalid_workspace_context"{t.Fatal(v)}
 if v:=SummarizeFleetGapDecisions(SummarizeFleetHypothesisGaps(nil),nil);v.Status!="no_review_opportunities"{t.Fatal(v)}
}
func TestGapDecisionCounts(t *testing.T){
 c:=GapDecisionCounts{Total:4,History:4}
 for _,decision:=range []string{"reviewed_gap","followup_required","manual_review_required","deferred_review"}{if !c.record(decision){t.Fatal(decision)}}
 if !validGapDecisionCounts(c)||c.current()!=4||c.record("resolved"){t.Fatal(c)}
}
