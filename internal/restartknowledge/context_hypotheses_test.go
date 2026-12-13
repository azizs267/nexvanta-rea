package restartknowledge

import (
 "encoding/json"
 "testing"
)

func TestContextHypotheses(t *testing.T){
 in:=HypothesisContextInput{Source:"native",Resolved:true,Boots:[]HypothesisBoot{{1,159},{2,159},{3,292},{4,292},{5,0}},Patterns:[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,2,3,5}},{"prior_application_marker",[]uint64{1,3}}},Maintenance:[]HypothesisMaintenance{{3,[]uint64{2}}}}
 r:=ReviewContextHypotheses(in)
 if r.Status!="review_available"||r.Total!=4||r.Items[0].Kind!="same_code_after_reported_maintenance"||r.Items[0].Code!=159||r.Items[3].Kind!="prior_sustained_cpu"||len(r.Items[3].BootRecords)!=2{t.Fatal(r)}
 reversed:=in;reversed.Boots=append([]HypothesisBoot{},in.Boots...);for i,j:=0,len(reversed.Boots)-1;i<j;i,j=i+1,j-1{reversed.Boots[i],reversed.Boots[j]=reversed.Boots[j],reversed.Boots[i]}
 a,_:=json.Marshal(r);b,_:=json.Marshal(ReviewContextHypotheses(reversed));if string(a)!=string(b){t.Fatal(string(a),string(b))}
 for _,tc:=range []struct{name string;change func(*HypothesisContextInput);want string}{
  {"invalid source",func(v *HypothesisContextInput){v.Source="other"},"invalid_context"},
  {"unresolved association",func(v *HypothesisContextInput){v.Resolved=false},"association_or_coverage_unavailable"},
  {"duplicate boot",func(v *HypothesisContextInput){v.Boots=append(v.Boots,v.Boots[0])},"invalid_context"},
  {"unknown record",func(v *HypothesisContextInput){v.Patterns=[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,99}}}},"invalid_context"},
  {"duplicate pattern reference",func(v *HypothesisContextInput){v.Patterns=[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,1}}}},"invalid_context"},
  {"unknown pattern",func(v *HypothesisContextInput){v.Patterns=[]HypothesisPattern{{"guess",[]uint64{1,2}}}},"invalid_context"},
  {"maintenance without numeric code",func(v *HypothesisContextInput){v.Maintenance=[]HypothesisMaintenance{{3,[]uint64{5}}}},"invalid_context"},
  {"invalid maintenance revision",func(v *HypothesisContextInput){v.Maintenance=[]HypothesisMaintenance{{2,[]uint64{1}}}},"invalid_context"},
 }{t.Run(tc.name,func(t *testing.T){v:=in;v.Boots=append([]HypothesisBoot{},in.Boots...);tc.change(&v);r:=ReviewContextHypotheses(v);if r.Status!=tc.want||len(r.Items)!=0{t.Fatal(r)}})}
 if r:=ReviewContextHypotheses(HypothesisContextInput{Source:"synthetic",Resolved:true});r.Status!="no_context_hypotheses"{t.Fatal(r)}
}
func TestContextHypothesisLimit(t *testing.T){
 in:=HypothesisContextInput{Source:"synthetic",Resolved:true}
 for i:=1;i<=40;i++{in.Boots=append(in.Boots,HypothesisBoot{uint64(i*2-1),uint32(i)},HypothesisBoot{uint64(i*2),uint32(i)})}
 r:=ReviewContextHypotheses(in);if r.Total!=40||r.Omitted!=8||len(r.Items)!=32||r.Items[0].Code!=1{t.Fatal(r)}
}
