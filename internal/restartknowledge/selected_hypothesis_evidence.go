package restartknowledge

import (
 "sort"
 "time"
)

type SelectedUpdateEvidence struct {
 At time.Time `json:"prior_update_at"`
 Records []uint64 `json:"update_record_ids"`
 EarlierBoots []uint64 `json:"earlier_same_code_boot_records"`
}
type SelectedBootEvidence struct {
 BootRecord uint64 `json:"boot_record"`
 At time.Time `json:"boot_observed_at"`
 Markers []uint64 `json:"numeric_marker_records"`
 Update *SelectedUpdateEvidence `json:"update_context,omitempty"`
}
type SelectedHypothesisEvidence struct {
 Status string `json:"status"`
 Source string `json:"source_class"`
 Code uint32 `json:"selected_code"`
 CollectedAt *time.Time `json:"collected_at,omitempty"`
 ReceivedAt *time.Time `json:"received_at,omitempty"`
 Boots []SelectedBootEvidence `json:"supporting_boots"`
 Hypotheses *ContextHypotheses `json:"hypotheses,omitempty"`
 Confirmation []string `json:"confirmation_evidence"`
 Limitation string `json:"limitation"`
}

func EmptySelectedHypothesisEvidence(source string,code uint32,status string) SelectedHypothesisEvidence {
 return SelectedHypothesisEvidence{Status:status,Source:source,Code:code,Boots:[]SelectedBootEvidence{},Confirmation:[]string{},Limitation:"Current same-source bounded System dossier, not necessarily post-request evidence. Numeric marker and boot references are distinct; neither establishes failure onset. Earlier same-code boots weaken a claim that a later update introduced that signature, not every update-related explanation. No inferred cause, probability, inspection or repair."}
}

// The authorized adapter supplies original validated snapshot projections.
// Reconcile exact selected-code boot and marker identities before reporting.
func ReviewSelectedHypothesisEvidence(in HypothesisContextInput,code uint32,boots []SelectedBootEvidence,collected,received,now time.Time) SelectedHypothesisEvidence {
 invalid:=EmptySelectedHypothesisEvidence(in.Source,code,"invalid_context")
 if code==0||now.IsZero(){return invalid}
 h:=reviewContextHypotheses(in,code)
 if h.Status=="invalid_context"{return invalid}
 if h.Status=="association_or_coverage_unavailable"{invalid.Status=h.Status;return invalid}
 if collected.IsZero()||received.Before(collected)||received.After(now)||now.Sub(collected)>15*time.Minute||len(boots)>100{return invalid}
 expected:=map[uint64]bool{};allBoots:=map[uint64]bool{}
 for _,b:=range in.Boots{allBoots[b.Record]=true;if b.Code==code{expected[b.Record]=true}}
 if len(boots)!=len(expected){return invalid}
 byID:=map[uint64]time.Time{};markers:=map[uint64]bool{}
 for _,b:=range boots{
  if !expected[b.BootRecord]||!byID[b.BootRecord].IsZero()||b.At.IsZero()||b.At.Before(collected.Add(-24*time.Hour))||b.At.After(collected)||len(b.Markers)==0||len(b.Markers)>32{return invalid}
  byID[b.BootRecord]=b.At
  for _,id:=range b.Markers{if id==0||allBoots[id]||markers[id]{return invalid};markers[id]=true}
 }
 out:=invalid
 for _,b:=range boots{
  b.Markers=append([]uint64{},b.Markers...);sort.Slice(b.Markers,func(i,j int)bool{return b.Markers[i]<b.Markers[j]})
  if u:=b.Update;u!=nil{
   if u.At.IsZero()||!u.At.Before(b.At)||u.At.Before(collected.Add(-48*time.Hour))||len(u.Records)==0||len(u.Records)>100||len(u.EarlierBoots)>100{return invalid}
   seen:=map[uint64]bool{}
   for _,id:=range u.Records{if id==0||allBoots[id]||markers[id]||seen[id]{return invalid};seen[id]=true}
   seen=map[uint64]bool{}
   for _,id:=range u.EarlierBoots{at,ok:=byID[id];if !ok||!at.Before(u.At)||seen[id]{return invalid};seen[id]=true}
   copy:=*u;copy.Records=append([]uint64{},u.Records...);copy.EarlierBoots=append([]uint64{},u.EarlierBoots...)
   sort.Slice(copy.Records,func(i,j int)bool{return copy.Records[i]<copy.Records[j]});sort.Slice(copy.EarlierBoots,func(i,j int)bool{return copy.EarlierBoots[i]<copy.EarlierBoots[j]});b.Update=&copy
  }
  out.Boots=append(out.Boots,b)
 }
 sort.Slice(out.Boots,func(i,j int)bool{return out.Boots[i].BootRecord<out.Boots[j].BootRecord})
 c,r:=collected.UTC(),received.UTC();out.CollectedAt=&c;out.ReceivedAt=&r;out.Hypotheses=&h
 out.Status="selected_code_not_observed_unverified"
 if len(out.Boots)>0{out.Status="selected_code_references_available";out.Confirmation=append(out.Confirmation,"Original failure onset and authorized dump parameters/stack evidence")}
 for _,b:=range out.Boots{if b.Update!=nil{out.Confirmation=append(out.Confirmation,"Verified installed update identity and pre-update signature comparison");break}}
 return out
}
