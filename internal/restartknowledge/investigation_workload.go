package restartknowledge

import (
 "sort"
 "time"
)

type InvestigationActionCounts struct {
 Pending int `json:"pending_actions"`
 Ready int `json:"review_first"`
 Deferred int `json:"deferred"`
}
type InvestigationOwnerWorkload struct {
 Owner string `json:"reported_owner"`
 InvestigationActionCounts
}
type InvestigationWorkloadSource struct {
 Source string `json:"source_class"`
 InvestigationActionCounts
 CurrentOwner InvestigationActionCounts `json:"current_reported_owner"`
 ChangedOwner InvestigationActionCounts `json:"changed_acknowledgement"`
 NoOwner InvestigationActionCounts `json:"no_acknowledgement"`
 Owners []InvestigationOwnerWorkload `json:"owners"`
 OwnerTotal int `json:"owner_total"`
 OwnerOmitted int `json:"owner_omitted"`
 OmittedOwnerActions InvestigationActionCounts `json:"omitted_owner_actions"`
}
type FleetInvestigationWorkload struct {
 Status string `json:"status"`
 InvestigationActionCounts
 SharedGroups int `json:"shared_review_groups"`
 SharedActions int `json:"actions_in_shared_groups"`
 Sources []InvestigationWorkloadSource `json:"sources"`
 Limitation string `json:"limitation"`
}

func EmptyInvestigationWorkload(status string) FleetInvestigationWorkload {
 return FleetInvestigationWorkload{Status:status,Sources:[]InvestigationWorkloadSource{},Limitation:"Counts current pending workspace-endpoint-kind actions, not unique tasks or technician capacity. Only matching acknowledgements supply reported owner labels, not authenticated assignments. Changed and missing acknowledgements are separate. Shared reviews remain independent actions; no workload subtraction, automatic assignment or verified repair. Counts include actions outside workspace display limits."}
}

func addInvestigationAction(c *InvestigationActionCounts,a WorkspaceAction){
 c.Pending++
 if a.Status=="review_first"{c.Ready++}else{c.Deferred++}
}

func SummarizeInvestigationWorkload(inputs []ReadinessInput,now time.Time) FleetInvestigationWorkload {
 invalid:=EmptyInvestigationWorkload("invalid_workspace_context")
 coordination:=CoordinateFleetInvestigations(inputs,now)
 if coordination.Status=="invalid_workspace_context"{return invalid}
 out:=EmptyInvestigationWorkload("no_pending_actions")
 sources:=map[string]*InvestigationWorkloadSource{"native":{Source:"native",Owners:[]InvestigationOwnerWorkload{}},"synthetic":{Source:"synthetic",Owners:[]InvestigationOwnerWorkload{}}}
 owners:=map[string]map[string]*InvestigationOwnerWorkload{"native":{},"synthetic":{}}
 for _,in:=range inputs{
  w:=in.Workspace
  r:=ReviewInvestigationReadiness(w,in.Followups,in.Tracking,now)
  p:=planReadinessActions(r,WorkspaceReviewLimit*CollectionAdviceLimit+CollectionHistoryLimit)
  accountability:=reviewAccountability(w,in.Followups,now,WorkspaceReviewLimit)
  if p.Status=="invalid_context"||p.Omitted!=0||p.Total!=r.Pending||(accountability.Status!="review_available"&&accountability.Status!="no_followup_requests"){return invalid}
  byDevice:=map[string]AccountabilityRow{}
  for _,a:=range accountability.Rows{byDevice[a.Device]=a}
  src:=sources[w.Source]
  for _,a:=range p.Items{
   ack,ok:=byDevice[a.Device];if !ok||ack.RequestRevision!=a.RequestRevision{return invalid}
   addInvestigationAction(&out.InvestigationActionCounts,a)
   addInvestigationAction(&src.InvestigationActionCounts,a)
   switch ack.Status{
   case "acknowledged":
    if ack.Current==nil||!ownerLabel.MatchString(ack.Current.Owner){return invalid}
    addInvestigationAction(&src.CurrentOwner,a)
    label:=ack.Current.Owner
    if owners[w.Source][label]==nil{owners[w.Source][label]=&InvestigationOwnerWorkload{Owner:label}}
    addInvestigationAction(&owners[w.Source][label].InvestigationActionCounts,a)
   case "review_changed":addInvestigationAction(&src.ChangedOwner,a)
   case "unacknowledged":addInvestigationAction(&src.NoOwner,a)
   default:return invalid
   }
  }
 }
 if out.Pending!=coordination.Pending||out.Ready!=coordination.Ready||out.Deferred!=coordination.Deferred{return invalid}
 out.SharedGroups=coordination.SharedGroups;out.SharedActions=coordination.SharedActions
 if out.Pending>0{out.Status="review_available"}
 for _,source:=range []string{"native","synthetic"}{
  s:=sources[source]
  for _,v:=range owners[source]{s.Owners=append(s.Owners,*v)}
  sort.Slice(s.Owners,func(i,j int)bool{a,b:=s.Owners[i],s.Owners[j];if a.Pending!=b.Pending{return a.Pending>b.Pending};return a.Owner<b.Owner})
  s.OwnerTotal=len(s.Owners)
  if len(s.Owners)>FleetOwnerDisplayLimit{
   s.OwnerOmitted=len(s.Owners)-FleetOwnerDisplayLimit
   for _,v:=range s.Owners[FleetOwnerDisplayLimit:]{s.OmittedOwnerActions.Pending+=v.Pending;s.OmittedOwnerActions.Ready+=v.Ready;s.OmittedOwnerActions.Deferred+=v.Deferred}
   s.Owners=s.Owners[:FleetOwnerDisplayLimit]
  }
  out.Sources=append(out.Sources,*s)
 }
 return out
}
