package restartknowledge

import (
 "sort"
 "time"
)

const PlanEvidenceLimit = 16

type PlanEvidenceRef struct {
 Section string `json:"section"`
 BootRecord uint64 `json:"boot_record,omitempty"`
 Record uint64 `json:"record_id,omitempty"`
 Revision int `json:"action_revision,omitempty"`
 At *time.Time `json:"observed_at,omitempty"`
 Until *time.Time `json:"observed_until,omitempty"`
}
type PlanEvidenceGroup struct {
 Kind string `json:"check_kind"`
 Status string `json:"status"`
 Total int `json:"total"`
 Truncated bool `json:"truncated"`
 Refs []PlanEvidenceRef `json:"references"`
 Quality *EvidenceQuality `json:"quality,omitempty"`
}

// BoundPlanEvidence validates and copies references, never inventing a
// timestamp for a marker whose time is not retained in the dossier.
func BoundPlanEvidence(kind string, refs []PlanEvidenceRef) PlanEvidenceGroup {
 out:=PlanEvidenceGroup{Kind:kind,Status:"invalid_evidence",Refs:[]PlanEvidenceRef{}}
 switch kind{case "resolve_association","resolve_record_identity","obtain_missing_evidence","inspect_crash_evidence","compare_failure_evidence","inspect_unclean_shutdown","compare_resource_context","compare_application_context","verify_restart_intent":default:out.Kind="";return out}
 if len(refs)>4096{return out}
 type key struct{section string;boot,record uint64;revision int;at,until time.Time}
 seen:=map[key]bool{}
 for _,r:=range refs{
  k:=key{section:r.Section,boot:r.BootRecord,record:r.Record,revision:r.Revision}
  if r.At!=nil{if r.At.IsZero(){return out};k.at=r.At.UTC()}
  if r.Until!=nil{if r.Until.IsZero(){return out};k.until=r.Until.UTC()}
  valid:=false
  switch r.Section{
  case "boot_observation":valid=r.BootRecord!=0&&r.Record==0&&r.Revision==0&&r.At!=nil&&r.Until==nil
  case "system_marker":valid=r.Record!=0&&r.Revision==0&&r.Until==nil
  case "maintenance_action":valid=r.Revision>=1&&r.Revision<=32&&r.BootRecord==0&&r.Record==0&&r.At!=nil&&r.Until==nil
  case "cpu_run","ram_run":valid=r.BootRecord!=0&&r.Record==0&&r.Revision==0&&r.At!=nil&&r.Until!=nil&&k.until.After(k.at)
  case "application_marker":valid=r.BootRecord!=0&&r.Record!=0&&r.Revision==0&&r.At!=nil&&r.Until==nil
  case "coverage":valid=r.BootRecord==0&&r.Record==0&&r.Revision==0&&r.At==nil&&r.Until==nil
  }
  if !valid{return out}
  seen[k]=true
 }
 keys:=make([]key,0,len(seen));for k:=range seen{keys=append(keys,k)}
 sort.Slice(keys,func(i,j int)bool{a,b:=keys[i],keys[j];if a.section!=b.section{return a.section<b.section};if a.boot!=b.boot{return a.boot<b.boot};if a.record!=b.record{return a.record<b.record};if a.revision!=b.revision{return a.revision<b.revision};if !a.at.Equal(b.at){return a.at.Before(b.at)};return a.until.Before(b.until)})
 out.Total=len(keys);out.Status="references_available"
 if out.Total==0{out.Status="no_retained_reference"}
 if len(keys)>PlanEvidenceLimit{out.Truncated=true;keys=keys[:PlanEvidenceLimit]}
 for _,k:=range keys{r:=PlanEvidenceRef{Section:k.section,BootRecord:k.boot,Record:k.record,Revision:k.revision};if !k.at.IsZero(){v:=k.at;r.At=&v};if !k.until.IsZero(){v:=k.until;r.Until=&v};out.Refs=append(out.Refs,r)}
 return out
}
