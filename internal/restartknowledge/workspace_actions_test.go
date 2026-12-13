package restartknowledge

import (
 "encoding/json"
 "fmt"
 "testing"
 "time"
)

func TestWorkspaceActions(t *testing.T){
 id:="00000000-0000-0000-0000-000000000001";other:="00000000-0000-0000-0000-000000000002"
 r:=InvestigationReadiness{Status:"requirements_pending",Total:4,Pending:3,Supported:1,Items:[]ReadinessRequirement{
  {Device:id,RequestRevision:2,Kind:"crash_metadata",Recommended:true,CollectionID:1,Stage:"receipt_reported",Status:"manual_review_required"},
  {Device:id,RequestRevision:2,Kind:"refresh_system",Recommended:true,Status:"not_requested"},
  {Device:other,RequestRevision:3,Kind:"system_marker_time",Recommended:true,CollectionID:2,Stage:"requested",Status:"association_unresolved"},
  {Device:other,RequestRevision:3,Kind:"refresh_system",CollectionID:3,Stage:"requested",Status:"supported_for_bounded_review"},
 }}
 p:=PlanReadinessActions(r)
 if p.Status!="review_available"||p.Total!=3||p.Ready!=2||p.Deferred!=1||p.Items[0].Action!="resolve_association"||p.Items[1].Kind!="refresh_system"||p.Items[2].BlockedByKind!="refresh_system"||p.Items[2].Status!="deferred"{t.Fatal(p)}
 v:=r;v.Items=append([]ReadinessRequirement{},r.Items...);v.Items[0],v.Items[3]=v.Items[3],v.Items[0]
 a,_:=json.Marshal(p);b,_:=json.Marshal(PlanReadinessActions(v));if string(a)!=string(b){t.Fatal(string(a),string(b))}
 for _,tc:=range []struct{name string;change func(*InvestigationReadiness)}{
  {"bad total",func(v *InvestigationReadiness){v.Total++}},
  {"duplicate",func(v *InvestigationReadiness){v.Items[0]=v.Items[1]}},
  {"different revision",func(v *InvestigationReadiness){v.Items[0].RequestRevision=4}},
  {"unknown status",func(v *InvestigationReadiness){v.Items[0].Status="healthy"}},
  {"unknown kind",func(v *InvestigationReadiness){v.Items[0].Kind="execute"}},
  {"bad stage",func(v *InvestigationReadiness){v.Items[0].Stage="done"}},
  {"missing collection",func(v *InvestigationReadiness){v.Items[0].CollectionID=0}},
  {"bad pending",func(v *InvestigationReadiness){v.Pending--;v.Supported++}},
 }{t.Run(tc.name,func(t *testing.T){v:=r;v.Items=append([]ReadinessRequirement{},r.Items...);tc.change(&v);p:=PlanReadinessActions(v);if p.Status!="invalid_context"||len(p.Items)!=0{t.Fatal(p)}})}
 if p:=PlanReadinessActions(InvestigationReadiness{Status:"no_requirements_identified"});p.Status!="no_pending_requirements"||p.Total!=0{t.Fatal(p)}
}

func TestWorkspaceActionLimit(t *testing.T){
 r:=InvestigationReadiness{Status:"requirements_pending",Total:40,Pending:40}
 for i:=1;i<=40;i++{r.Items=append(r.Items,ReadinessRequirement{Device:fmt.Sprintf("00000000-0000-0000-0000-%012d",i),RequestRevision:i+1,Kind:"refresh_system",Recommended:true,Status:"not_requested"})}
 p:=PlanReadinessActions(r);if p.Total!=40||p.Ready!=40||p.Omitted!=8||len(p.Items)!=32{t.Fatal(p)}
}

func TestWorkspaceActionsFromReadiness(t *testing.T){
 n:=time.Date(2026,12,13,12,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 r:=ReviewInvestigationReadiness(w,f,ReviewCollectionTracking(w,f,n),n)
 p:=PlanReadinessActions(r);if p.Ready!=1||p.Items[0].Kind!="refresh_system"||p.Items[0].Action!="review_collection_recommendation"{t.Fatal(p)}
}
