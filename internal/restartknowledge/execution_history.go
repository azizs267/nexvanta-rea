package restartknowledge

import "time"

const ExecutionHistoryLimit = 384

type ExecutionRequest struct {
 ExpectedRevision int `json:"expected_revision"`
 AssignmentRevision int `json:"assignment_revision"`
 Action string `json:"action"`
 Finding string `json:"finding"`
}

type ExecutionEvent struct {
 Revision int `json:"revision"`
 AssignmentRevision int `json:"assignment_revision"`
 AssignmentHistoryRevision int `json:"assignment_history_revision"`
 Action string `json:"action"`
 Finding string `json:"finding"`
 At time.Time `json:"at"`
}

type ExecutionProgress struct {
 AssignmentRevision int `json:"assignment_revision"`
 Stage string `json:"stage"`
 Finding string `json:"reported_finding,omitempty"`
 UpdatedAt time.Time `json:"updated_at"`
}

func validExecutionRequest(in ExecutionRequest) bool {
 if in.ExpectedRevision<0||in.AssignmentRevision<1{return false}
 switch in.Action{
 case "start","report_review_complete":return in.Finding==""
 case "report_finding":switch in.Finding{case "evidence_reviewed","evidence_gap","association_conflict","no_relevant_marker_reported":return true}
 }
 return false
}

func nextExecution(p ExecutionProgress,e ExecutionEvent)(ExecutionProgress,bool){
 switch e.Action{
 case "start":if p.Stage!=""{return p,false};p.Stage="started"
 case "report_finding":if p.Stage!="started"&&p.Stage!="finding_reported"{return p,false};p.Stage="finding_reported";p.Finding=e.Finding
 case "report_review_complete":if p.Stage!="finding_reported"||p.Finding!="evidence_reviewed"{return p,false};p.Stage="review_complete_reported"
 default:return p,false
 }
 p.AssignmentRevision=e.AssignmentRevision;p.UpdatedAt=e.At
 return p,true
}

// Replay against the assignment history prefix recorded with each event.
// Equal timestamps are ordered by the retained assignment revision.
func replayExecution(history []ExecutionEvent,assignments []AssignmentEvent,opened,now time.Time)(map[int]ExecutionProgress,bool){
 if len(history)>ExecutionHistoryLimit{return nil,false}
 if _,ok:=replayAssignments(assignments,opened,now);!ok{return nil,false}
 out:=map[int]ExecutionProgress{}
 active:=map[assignmentKey]AssignmentEvent{}
 prev:=opened;cursor:=0
 for i,e:=range history{
  if e.Revision!=i+1||e.At.Before(prev)||e.At.After(now)||e.AssignmentHistoryRevision<cursor||e.AssignmentHistoryRevision>len(assignments)||e.AssignmentRevision>e.AssignmentHistoryRevision||!validExecutionRequest(ExecutionRequest{0,e.AssignmentRevision,e.Action,e.Finding}){return nil,false}
  for cursor<e.AssignmentHistoryRevision{
   a:=assignments[cursor];if a.At.After(e.At){return nil,false}
   k:=assignmentKey{a.Device,a.RequestRevision,a.Kind}
   if a.Action=="assign"{active[k]=a}else{delete(active,k)}
   cursor++
  }
  if cursor<len(assignments)&&assignments[cursor].At.Before(e.At){return nil,false}
  a:=assignments[e.AssignmentRevision-1]
  if a.Action!="assign"||active[assignmentKey{a.Device,a.RequestRevision,a.Kind}].Revision!=a.Revision{return nil,false}
  p,ok:=nextExecution(out[a.Revision],e);if !ok{return nil,false};out[a.Revision]=p;prev=e.At
 }
 return out,true
}

func appendExecution(history []ExecutionEvent,assignments []AssignmentEvent,in ExecutionRequest,opened,now time.Time)([]ExecutionEvent,int){
 if !validExecutionRequest(in){return history,422}
 if in.ExpectedRevision!=len(history)||len(history)>=ExecutionHistoryLimit{return history,409}
 next:=append(append([]ExecutionEvent{},history...),ExecutionEvent{len(history)+1,in.AssignmentRevision,len(assignments),in.Action,in.Finding,now.UTC()})
 if _,ok:=replayExecution(next,assignments,opened,now);!ok{return history,409}
 return next,200
}
