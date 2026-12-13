package restartknowledge

import "sort"

// Context hypotheses are review directions linked to exact boot anchors.
// They do not estimate probability of cause or verify a repair.
type HypothesisBoot struct {
 Record uint64
 Code uint32
}
type HypothesisPattern struct {
 Kind string
 Records []uint64
}
type HypothesisMaintenance struct {
 Revision int
 Records []uint64
}
type HypothesisContextInput struct {
 Source string
 Resolved bool
 Boots []HypothesisBoot
 Patterns []HypothesisPattern
 Maintenance []HypothesisMaintenance
}
type ContextHypothesis struct {
 Kind string `json:"kind"`
 Code uint32 `json:"selected_code,omitempty"`
 BootRecords []uint64 `json:"boot_records"`
 ActionRevision int `json:"action_revision,omitempty"`
 Check string `json:"confirmation_check"`
}
type ContextHypotheses struct {
 Status string `json:"status"`
 Source string `json:"source_class"`
 Total int `json:"total"`
 Omitted int `json:"omitted"`
 Items []ContextHypothesis `json:"items"`
 Limitation string `json:"limitation"`
}

const ContextHypothesisLimit = 32

func ReviewContextHypotheses(in HypothesisContextInput) ContextHypotheses {
 return reviewContextHypotheses(in,0)
}

// Filter before applying the display limit, but validate all input records.
func reviewContextHypotheses(in HypothesisContextInput,selected uint32) ContextHypotheses {
 invalid:=ContextHypotheses{Status:"invalid_context",Source:in.Source,Items:[]ContextHypothesis{},Limitation:"Review directions only, not causes or probabilities. Repeated numeric codes and temporal context do not identify a failed component. Prior resource or application markers precede boot observation, not necessarily failure onset. Reported maintenance is unverified. Missing context does not establish absence or recovery."}
 if in.Source!="native"&&in.Source!="synthetic"{return invalid}
 if !in.Resolved{invalid.Status="association_or_coverage_unavailable";return invalid}
 if len(in.Boots)>100||len(in.Patterns)>3||len(in.Maintenance)>32{return invalid}
 byRecord:=map[uint64]uint32{};byCode:=map[uint32][]uint64{}
 for _,b:=range in.Boots{
  if b.Record==0{return invalid};if _,ok:=byRecord[b.Record];ok{return invalid}
  byRecord[b.Record]=b.Code
  if b.Code!=0{byCode[b.Code]=append(byCode[b.Code],b.Record)}
 }
 out:=invalid;out.Status="no_context_hypotheses"
 add:=func(kind string,code uint32,records []uint64,rev int,check string){
  if selected!=0&&code!=selected{return}
  ids:=append([]uint64{},records...);sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]})
  out.Items=append(out.Items,ContextHypothesis{kind,code,ids,rev,check})
 }
 for code,ids:=range byCode{if len(ids)>=2{add("recurring_numeric_signature",code,ids,0,"Compare authorized dump parameters and stack evidence for the exact repeated numeric signature.")}}
 seenPatterns:=map[string]bool{}
 for _,p:=range in.Patterns{
  if seenPatterns[p.Kind]||len(p.Records)<2||len(p.Records)>32{return invalid};seenPatterns[p.Kind]=true
  var check string
  switch p.Kind{case "prior_sustained_cpu":check="Confirm sustained CPU pressure and process attribution before failure onset.";case "prior_sustained_ram":check="Confirm memory pressure, commit usage and failure timeline.";case "prior_application_marker":check="Compare original application signatures, versions and failure timing.";default:return invalid}
  seen:=map[uint64]bool{};matches:=map[uint32][]uint64{}
  for _,id:=range p.Records{code,ok:=byRecord[id];if !ok||seen[id]{return invalid};seen[id]=true;if code!=0{matches[code]=append(matches[code],id)}}
  for code,ids:=range matches{if len(ids)>=2{add(p.Kind,code,ids,0,check)}}
 }
 seenAttempts:=map[int]bool{}
 for _,m:=range in.Maintenance{
  if m.Revision<3||m.Revision>32||seenAttempts[m.Revision]||len(m.Records)==0||len(m.Records)>100{return invalid};seenAttempts[m.Revision]=true
  seen:=map[uint64]bool{};matches:=map[uint32][]uint64{}
  for _,id:=range m.Records{code,ok:=byRecord[id];if !ok||code==0||seen[id]{return invalid};seen[id]=true;matches[code]=append(matches[code],id)}
  for code,ids:=range matches{add("same_code_after_reported_maintenance",code,ids,m.Revision,"Compare the retained action-time signature baseline with later original markers and review actual authorized maintenance evidence.")}
 }
 rank:=func(kind string)int{switch kind{case "same_code_after_reported_maintenance":return 0;case "recurring_numeric_signature":return 1;case "prior_sustained_cpu":return 2;case "prior_sustained_ram":return 3;default:return 4}}
 sort.Slice(out.Items,func(i,j int)bool{a,b:=out.Items[i],out.Items[j];ra,rb:=rank(a.Kind),rank(b.Kind);if ra!=rb{return ra<rb};if a.Code!=b.Code{return a.Code<b.Code};return a.ActionRevision<b.ActionRevision})
 out.Total=len(out.Items);if out.Total>0{out.Status="review_available"}
 if out.Total>ContextHypothesisLimit{out.Omitted=out.Total-ContextHypothesisLimit;out.Items=out.Items[:ContextHypothesisLimit]}
 return out
}
