package restartknowledge

import (
 "testing"
 "time"
)

func TestSelectedHypothesisEvidence(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);c:=n.Add(-time.Minute)
 in:=HypothesisContextInput{Source:"native",Resolved:true,Boots:[]HypothesisBoot{{1,159},{2,159},{3,292},{4,292}},Patterns:[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,2,3}}}}
 boots:=[]SelectedBootEvidence{{1,c.Add(-time.Hour),[]uint64{11},nil},{2,c.Add(-time.Minute),[]uint64{12},&SelectedUpdateEvidence{c.Add(-30*time.Minute),[]uint64{20},[]uint64{1}}}}
 r:=ReviewSelectedHypothesisEvidence(in,159,boots,c,n,n)
 if r.Status!="selected_code_references_available"||len(r.Boots)!=2||r.Hypotheses.Total!=2||r.Hypotheses.Items[1].Kind!="prior_sustained_cpu"||len(r.Confirmation)!=2||r.Boots[1].Update.EarlierBoots[0]!=1{t.Fatal(r)}
 for _,tc:=range []struct{name string;change func(*HypothesisContextInput,*[]SelectedBootEvidence,*time.Time);want string}{
  {"wrong code boot",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].BootRecord=3},"invalid_context"},
  {"duplicate marker",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].Markers=[]uint64{11}},"invalid_context"},
  {"marker is boot",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].Markers=[]uint64{3}},"invalid_context"},
  {"missing boot",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){*b=(*b)[:1]},"invalid_context"},
  {"invalid counter reference",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].Update.EarlierBoots=[]uint64{3}},"invalid_context"},
  {"counter not earlier",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].Update.EarlierBoots=[]uint64{2}},"invalid_context"},
  {"update marker overlap",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){(*b)[1].Update.Records=[]uint64{11}},"invalid_context"},
  {"stale snapshot",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){*c=n.Add(-16*time.Minute)},"invalid_context"},
  {"association unresolved",func(i *HypothesisContextInput,b *[]SelectedBootEvidence,c *time.Time){i.Resolved=false},"association_or_coverage_unavailable"},
 }{t.Run(tc.name,func(t *testing.T){v:=in;b:=append([]SelectedBootEvidence{},boots...);u:=*b[1].Update;b[1].Update=&u;at:=c;tc.change(&v,&b,&at);r:=ReviewSelectedHypothesisEvidence(v,159,b,at,n,n);if r.Status!=tc.want||len(r.Boots)!=0||r.Hypotheses!=nil{t.Fatal(r)}})}
 r=ReviewSelectedHypothesisEvidence(in,99,nil,c,n,n);if r.Status!="selected_code_not_observed_unverified"||r.Hypotheses.Total!=0{t.Fatal(r)}
}
func TestSelectedHypothesisBeforeDisplayLimit(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);in:=HypothesisContextInput{Source:"synthetic",Resolved:true}
 for i:=1;i<=40;i++{in.Boots=append(in.Boots,HypothesisBoot{uint64(i*2-1),uint32(i)},HypothesisBoot{uint64(i*2),uint32(i)})}
 if r:=ReviewContextHypotheses(in);r.Total!=40||r.Omitted!=8{t.Fatal(r)}
 r:=ReviewSelectedHypothesisEvidence(in,40,[]SelectedBootEvidence{{79,n,[]uint64{101},nil},{80,n,[]uint64{102},nil}},n,n,n)
 if r.Status!="selected_code_references_available"||r.Hypotheses.Total!=1||r.Hypotheses.Omitted!=0||r.Hypotheses.Items[0].Code!=40{t.Fatal(r)}
}
