package restartknowledge

import (
 "regexp"
 "time"
)

const ResolutionHistoryLimit = 384
var resolutionContext = regexp.MustCompile(`^[0-9a-f]{64}$`)

type ResolutionTarget struct {
 AssignmentRevision int `json:"assignment_revision"`
 FindingRevision int `json:"finding_revision"`
 Context string `json:"review_context"`
}
type ResolutionRequest struct {
 ExpectedRevision int `json:"expected_revision"`
 ResolutionTarget
 Action string `json:"action"`
 Finding string `json:"finding"`
}
type ResolutionEvent struct {
 Revision int `json:"revision"`
 ResolutionTarget
 Action string `json:"action"`
 Finding string `json:"finding"`
 At time.Time `json:"at"`
}
type ResolutionProgress struct {
 ResolutionTarget
 Stage string `json:"stage"`
 Finding string `json:"revised_reported_finding,omitempty"`
 FindingAt time.Time `json:"finding_at,omitempty"`
 UpdatedAt time.Time `json:"updated_at"`
}

func validResolutionRequest(in ResolutionRequest) bool {
 if in.ExpectedRevision<0||in.AssignmentRevision<1||in.AssignmentRevision>192||in.FindingRevision<1||in.FindingRevision>384||!resolutionContext.MatchString(in.Context){return false}
 switch in.Action{
 case "start","report_review_complete":return in.Finding==""
 case "report_finding":switch in.Finding{case "evidence_reviewed","evidence_gap","association_conflict","no_relevant_marker_reported":return true}
 }
 return false
}

func replayResolution(history []ResolutionEvent,opened,now time.Time)(map[int]ResolutionProgress,bool){
 if opened.IsZero()||now.IsZero()||opened.After(now)||len(history)>ResolutionHistoryLimit{return nil,false}
 out:=map[int]ResolutionProgress{};prev:=opened
 for i,e:=range history{
  if e.Revision!=i+1||e.At.Before(prev)||e.At.After(now)||!validResolutionRequest(ResolutionRequest{0,e.ResolutionTarget,e.Action,e.Finding}){return nil,false}
  p,exists:=out[e.AssignmentRevision]
  if e.Action=="start"{
   if exists&&(p.ResolutionTarget==e.ResolutionTarget||p.FindingRevision>e.FindingRevision){return nil,false}
   p=ResolutionProgress{ResolutionTarget:e.ResolutionTarget,Stage:"started"}
  }else{
   if !exists||p.ResolutionTarget!=e.ResolutionTarget{return nil,false}
   switch e.Action{
   case "report_finding":if p.Stage!="started"&&p.Stage!="finding_reported"{return nil,false};p.Stage="finding_reported";p.Finding=e.Finding;p.FindingAt=e.At
   case "report_review_complete":if p.Stage!="finding_reported"||p.Finding!="evidence_reviewed"{return nil,false};p.Stage="review_complete_reported"
   }
  }
  p.UpdatedAt=e.At;out[e.AssignmentRevision]=p;prev=e.At
 }
 return out,true
}

// Only the exact server-generated current queue target is mutable.
func appendResolution(history []ResolutionEvent,targets []ResolutionTarget,in ResolutionRequest,opened,now time.Time)([]ResolutionEvent,int){
 if !validResolutionRequest(in){return history,422}
 if in.ExpectedRevision!=len(history)||len(history)>=ResolutionHistoryLimit{return history,409}
 allowed:=false;for _,t:=range targets{if t==in.ResolutionTarget{allowed=true}}
 if !allowed{return history,409}
 next:=append(append([]ResolutionEvent{},history...),ResolutionEvent{len(history)+1,in.ResolutionTarget,in.Action,in.Finding,now.UTC()})
 if _,ok:=replayResolution(next,opened,now);!ok{return history,409}
 return next,200
}
