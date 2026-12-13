package restartknowledge

import (
 "regexp"
 "time"
)

const AssignmentHistoryLimit = 192
var assignmentDevice = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var assignmentOwner = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var assignmentContext = regexp.MustCompile(`^[0-9a-f]{64}$`)
var assignmentKind = regexp.MustCompile(`^[a-z][a-z_]{0,63}$`)

type AssignmentRequest struct {
 ExpectedRevision int `json:"expected_revision"`
 Action string `json:"action"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 Context string `json:"action_context"`
 Owner string `json:"reported_owner"`
}

type AssignmentEvent struct {
 Revision int `json:"revision"`
 Action string `json:"action"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 Context string `json:"action_context"`
 Owner string `json:"reported_owner"`
 At time.Time `json:"at"`
}

type assignmentKey struct { Device string; RequestRevision int; Kind string }

func assignmentPayload(in AssignmentRequest) bool {
 return in.ExpectedRevision>=0 && (in.Action=="assign"||in.Action=="release") && assignmentDevice.MatchString(in.Device) && in.RequestRevision>=2 && assignmentKind.MatchString(in.Kind) && assignmentContext.MatchString(in.Context) && assignmentOwner.MatchString(in.Owner)
}

// The caller separately checks workspace request references and evidence eligibility.
func replayAssignments(history []AssignmentEvent,opened,now time.Time)(map[assignmentKey]AssignmentEvent,bool){
 if opened.IsZero()||now.IsZero()||opened.After(now)||len(history)>AssignmentHistoryLimit{return nil,false}
 active:=map[assignmentKey]AssignmentEvent{}
 prev:=opened
 for i,e:=range history{
  if e.Revision!=i+1||e.At.Before(prev)||e.At.After(now)||!assignmentPayload(AssignmentRequest{0,e.Action,e.Device,e.RequestRevision,e.Kind,e.Context,e.Owner}){return nil,false}
  k:=assignmentKey{e.Device,e.RequestRevision,e.Kind};old,exists:=active[k]
  if e.Action=="assign"{
   if exists&&old.Context==e.Context&&old.Owner==e.Owner{return nil,false}
   active[k]=e
  }else{
   if !exists||old.Context!=e.Context||old.Owner!=e.Owner{return nil,false}
   delete(active,k)
  }
  prev=e.At
 }
 return active,true
}

// appendAssignment is copy-on-write, with an independent optimistic revision.
func appendAssignment(history []AssignmentEvent,in AssignmentRequest,opened,now time.Time)([]AssignmentEvent,int){
 if !assignmentPayload(in){return history,422}
 if in.ExpectedRevision!=len(history)||len(history)>=AssignmentHistoryLimit{return history,409}
 next:=append(append([]AssignmentEvent{},history...),AssignmentEvent{len(history)+1,in.Action,in.Device,in.RequestRevision,in.Kind,in.Context,in.Owner,now.UTC()})
 if _,ok:=replayAssignments(next,opened,now);!ok{return history,409}
 return next,200
}
