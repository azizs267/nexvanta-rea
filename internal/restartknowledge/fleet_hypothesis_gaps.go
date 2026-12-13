package restartknowledge

import "sort"

type GapEndpointInput struct {
 Device string
 RequestRevision int
 Confirmation HypothesisConfirmationReport
}
type GapWorkspaceInput struct {
 Source string
 Code uint32
 Endpoints []GapEndpointInput
}
type HypothesisGapCounts struct {
 Requests int `json:"endpoint_requests"`
 Unavailable int `json:"evidence_unavailable"`
 Invalid int `json:"invalid_confirmation_context"`
 Absent int `json:"selected_code_not_observed_unverified"`
 Review int `json:"additional_confirmation_required"`
 Checks int `json:"confirmation_checks"`
 Missing int `json:"no_current_requirement"`
 Unrequested int `json:"recommended_not_requested"`
 TrackedPending int `json:"tracked_confirmation_pending"`
 Mismatch int `json:"receipt_context_not_matched"`
 Bounded int `json:"bounded_context_confirmation_pending"`
 Manual int `json:"manual_confirmation"`
 Collections int `json:"distinct_linked_workspace_collections"`
 Omitted int `json:"omitted_hypotheses"`
}
type HypothesisGapWorkspace struct {
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 Opportunities int `json:"review_opportunities"`
 HypothesisGapCounts
}
type HypothesisGapSource struct {
 Source string `json:"source_class"`
 DistinctDevices int `json:"distinct_devices"`
 HypothesisGapCounts
}
type FleetHypothesisGaps struct {
 Status string `json:"status"`
 DistinctDevices int `json:"distinct_devices"`
 HypothesisGapCounts
 Sources []HypothesisGapSource `json:"sources"`
 Workspaces []HypothesisGapWorkspace `json:"workspaces"`
 Queue *HypothesisGapQueue `json:"review_queue,omitempty"`
 Limitation string `json:"limitation"`
}
func EmptyFleetHypothesisGaps(status string) FleetHypothesisGaps {
 return FleetHypothesisGaps{Status:status,Sources:[]HypothesisGapSource{},Workspaces:[]HypothesisGapWorkspace{},Limitation:"Current workspace endpoint requests only. Checks overlap; linked collection IDs count once per workspace, never across workspaces. Matching bounded context still requires confirmation. Missing observations do not establish recovery. Omitted hypotheses are not counted as evaluated checks. No automatic requests, diagnosis or closure."}
}
func addGapCounts(a *HypothesisGapCounts,b HypothesisGapCounts){
 a.Requests+=b.Requests;a.Unavailable+=b.Unavailable;a.Invalid+=b.Invalid;a.Absent+=b.Absent;a.Review+=b.Review;a.Checks+=b.Checks;a.Missing+=b.Missing;a.Unrequested+=b.Unrequested;a.TrackedPending+=b.TrackedPending;a.Mismatch+=b.Mismatch;a.Bounded+=b.Bounded;a.Manual+=b.Manual;a.Collections+=b.Collections;a.Omitted+=b.Omitted
}
// Aggregate only server-generated confirmation projections. Reject malformed
// partitions; explicit invalid endpoint projections remain visible as gaps.
func SummarizeFleetHypothesisGaps(inputs []GapWorkspaceInput) FleetHypothesisGaps {
 invalid:=EmptyFleetHypothesisGaps("invalid_workspace_context")
 if len(inputs)>32{return invalid}
 out:=EmptyFleetHypothesisGaps("no_endpoint_requests")
 type workspaceKey struct{source string;code uint32}
 type collectionKey struct{device string;kind string}
 seen:=map[workspaceKey]bool{};all:=map[string]bool{}
 sources:=map[string]*HypothesisGapSource{"native":{Source:"native"},"synthetic":{Source:"synthetic"}}
 devices:=map[string]map[string]bool{"native":{},"synthetic":{}}
 opportunityTotal:=0
 for _,w:=range inputs{
  key:=workspaceKey{w.Source,w.Code};src:=sources[w.Source]
  if src==nil||w.Code==0||seen[key]||len(w.Endpoints)>64{return invalid};seen[key]=true
  row:=HypothesisGapWorkspace{Source:w.Source,Code:w.Code}
  local:=map[string]bool{};revisions:=map[int]bool{};collections:=map[int]collectionKey{};linked:=map[collectionKey]HypothesisConfirmationCheck{};manualDevices:=map[string]bool{}
  for _,e:=range w.Endpoints{
   r:=e.Confirmation
   if !reportDeviceID.MatchString(e.Device)||local[e.Device]||e.RequestRevision<2||e.RequestRevision>65||revisions[e.RequestRevision]||r.Source!=w.Source||r.Code!=w.Code||r.OmittedHypotheses<0||r.OmittedHypotheses>32||len(r.Rows)>ContextHypothesisLimit+2{return invalid}
   local[e.Device]=true;revisions[e.RequestRevision]=true;all[e.Device]=true;devices[w.Source][e.Device]=true
   row.Requests++
   if r.Status!="additional_confirmation_required"{
    if r.Checks!=0||r.BoundedContext!=0||r.OmittedHypotheses!=0||len(r.Rows)!=0{return invalid}
    switch r.Status{case "invalid_context":row.Invalid++;case "evidence_context_unavailable":row.Unavailable++;case "selected_code_not_observed_unverified":row.Absent++;default:return invalid};continue
   }
   if len(r.Rows)==0{return invalid};row.Review++;row.Omitted+=r.OmittedHypotheses
   count,bounded:=0,0
   for _,h:=range r.Rows{
    if len(h.Checks)<2||len(h.Checks)>3{return invalid}
    for _,c:=range h.Checks{
     count++
     switch c.Kind{case "original_marker_timing","authorized_dump_analysis","cpu_pressure_attribution","memory_pressure_attribution","application_signature_identity","maintenance_baseline_review","verified_update_identity":default:return invalid}
     expected:=map[string]string{"original_marker_timing":"system_marker_time","authorized_dump_analysis":"crash_metadata","cpu_pressure_attribution":"resource_coverage","memory_pressure_attribution":"resource_coverage","application_signature_identity":"application_coverage","maintenance_baseline_review":"maintenance_baseline","verified_update_identity":""}[c.Kind]
     if c.CollectionKind!=expected||c.CollectionID<0||c.CollectionID>192{return invalid}
     if c.CollectionKind!=""{
      k:=collectionKey{e.Device,c.CollectionKind};if old,ok:=linked[k];ok&&(old.Status!=c.Status||old.CollectionID!=c.CollectionID||old.ReadinessStatus!=c.ReadinessStatus||old.ReportedStage!=c.ReportedStage){return invalid};linked[k]=c
     }
     if c.CollectionID>0{
      k:=collectionKey{e.Device,c.CollectionKind};if old,ok:=collections[c.CollectionID];ok&&old!=k{return invalid};collections[c.CollectionID]=k
      switch c.ReportedStage{case "requested","receipt_reported","review_reported","gap_reported":default:return invalid}
     }else if c.ReportedStage!=""{return invalid}
     switch c.Status{
     case "manual_confirmation_required":if expected!=""||c.CollectionID!=0||c.ReadinessStatus!=""{return invalid};row.Manual++;manualDevices[e.Device]=true
     case "no_current_collection_requirement":if expected==""||c.CollectionID!=0||c.ReadinessStatus!=""{return invalid};row.Missing++
     case "confirmation_evidence_pending":
      if expected==""{return invalid};if c.CollectionID==0{if c.ReadinessStatus!="not_requested"{return invalid};row.Unrequested++}else{switch c.ReadinessStatus{case "endpoint_unavailable","manual_review_required","awaiting_eligible_snapshot","validation_unavailable","association_unresolved","selected_marker_unavailable":default:return invalid};row.TrackedPending++}
     case "receipt_context_not_matched":if expected==""||c.CollectionID==0||c.ReadinessStatus!="supported_for_bounded_review"{return invalid};row.Mismatch++
     case "bounded_context_available_confirmation_pending":if expected!="system_marker_time"||c.CollectionID==0||c.ReadinessStatus!="supported_for_bounded_review"{return invalid};row.Bounded++;bounded++
     default:return invalid
     }
    }
   }
   if r.Checks!=count||r.BoundedContext!=bounded{return invalid};row.Checks+=count
  }
  row.Opportunities=len(linked)+len(manualDevices)+row.Invalid+row.Unavailable+row.Absent;opportunityTotal+=row.Opportunities
  row.Collections=len(collections);addGapCounts(&src.HypothesisGapCounts,row.HypothesisGapCounts);addGapCounts(&out.HypothesisGapCounts,row.HypothesisGapCounts);out.Workspaces=append(out.Workspaces,row)
 }
 out.DistinctDevices=len(all)
 for _,source:=range []string{"native","synthetic"}{s:=sources[source];s.DistinctDevices=len(devices[source]);out.Sources=append(out.Sources,*s)}
 sort.Slice(out.Workspaces,func(i,j int)bool{a,b:=out.Workspaces[i],out.Workspaces[j];if a.Source!=b.Source{return a.Source<b.Source};if a.Invalid+a.Unavailable!=b.Invalid+b.Unavailable{return a.Invalid+a.Unavailable>b.Invalid+b.Unavailable};if a.Checks!=b.Checks{return a.Checks>b.Checks};return a.Code<b.Code})
 queue:=buildHypothesisGapQueue(inputs)
 if queue.Total!=opportunityTotal||queue.Checks!=out.Checks||queue.ContextReviews!=out.Invalid+out.Unavailable+out.Absent{return invalid}
 out.Queue=&queue
 if out.Requests>0{out.Status="review_available"}
 return out
}
