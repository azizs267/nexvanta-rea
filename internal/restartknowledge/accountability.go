package restartknowledge

import (
 "regexp"
 "strings"
 "time"
)

const AccountabilityLimit = 128
var ownerLabel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Acknowledgements record operator assertions, not authenticated ownership.
type Acknowledgement struct {
 Baseline *EvidenceBaseline `json:"evidence_baseline,omitempty"`
 EvidenceContext string `json:"evidence_context,omitempty"`
 Revision int `json:"revision"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Context string `json:"reason_context"`
 Owner string `json:"reported_owner"`
 At time.Time `json:"at"`
}
type AcknowledgeRequest struct {
 EvidenceContext string `json:"evidence_context"`
 ExpectedRevision int `json:"expected_revision"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Context string `json:"reason_context"`
 Owner string `json:"reported_owner"`
}
type AccountabilityRow struct {
 Collection *CollectionAdvisor `json:"collection_advisor,omitempty"`
 Delta *EvidenceDelta `json:"evidence_delta,omitempty"`
 Triage *EvidenceTriage `json:"evidence_triage,omitempty"`
 EvidenceContext string `json:"evidence_context"`
 ChangeReason string `json:"change_reason,omitempty"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Context string `json:"reason_context"`
 Status string `json:"status"`
 Current *Acknowledgement `json:"current,omitempty"`
}
type AccountabilityReport struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 Rows []AccountabilityRow `json:"rows"`
 History []Acknowledgement `json:"history"`
 Limitation string `json:"limitation"`
}

var acknowledgementKinds = []string{"later_numeric_code","live_persistent_signal","historical_persistence","task_or_rule_evidence_gap","signature_evidence_gap","action_not_reported","observation_pending","quiet_rule_unverified","code_absence_unverified"}

func validAckContext(context string) bool {
 if len(context)==0||len(context)>256{return false}
 prev:=-1
 for _,kind:=range strings.Split(context,","){
  index:=-1
  for i,k:=range acknowledgementKinds{if kind==k{index=i;break}}
  if index<=prev{return false};prev=index
 }
 return true
}

func ackContext(item WorkspaceEscalationItem) string {
 kinds:=[]string{}
 for _,r:=range item.Reasons{kinds=append(kinds,r.Kind)}
 return strings.Join(kinds,",")
}

// Called only after the base workspace review history is validated.
func validAcknowledgements(w ClusterWorkspace,now time.Time) bool {
 if len(w.Acknowledgements)>AccountabilityLimit{return false}
 prev:=w.OpenedAt
 for i,a:=range w.Acknowledgements{
  if a.Revision!=i+1||a.At.Before(prev)||a.At.After(now)||!ownerLabel.MatchString(a.Owner)||!validAckContext(a.Context)||(a.EvidenceContext!=""&&!evidenceContextRE.MatchString(a.EvidenceContext))||a.RequestRevision<2||a.RequestRevision>w.Revision{return false}
  r:=w.Reviews[a.RequestRevision-2]
  if r.Finding!="follow_up_requested"||r.Device!=a.Device||a.At.Before(r.At){return false}
  if !validEvidenceBaseline(w,a){return false}
  prev=a.At
 }
 return true
}

func ReviewAccountability(w ClusterWorkspace,f FollowupReport,now time.Time) AccountabilityReport {
 return reviewAccountability(w,f,now,WorkspaceEscalationLimit)
}

func reviewAccountability(w ClusterWorkspace,f FollowupReport,now time.Time,limit int) AccountabilityReport {
 out:=AccountabilityReport{Status:"invalid_context",Rows:[]AccountabilityRow{},History:[]Acknowledgement{},Limitation:"Reported owner label only. Acknowledgement applies to the latest request, reason set and projected evidence fingerprint, not verified repair. New requests, reason or evidence changes and legacy records without fingerprints require review; no notification or task assignment. Only the displayed endpoint queue is actionable."}
 q:=reviewWorkspaceEscalation(w,f,now,limit)
 if q.Status!="review_available"&&q.Status!="no_followup_requests"{return out}
 out.Status=q.Status;out.Revision=len(w.Acknowledgements)
 out.History=append(out.History,w.Acknowledgements...)
 latest:=map[string]Acknowledgement{}
 for _,a:=range w.Acknowledgements{latest[a.Device]=a}
 rows:=map[string]FollowupRow{}
 for _,row:=range f.Rows{rows[row.Device]=row}
 for _,item:=range q.Items{
  r:=AccountabilityRow{Device:item.Device,RequestRevision:item.RequestRevision,Context:ackContext(item),Status:"unacknowledged"}
  r.EvidenceContext=evidenceContext(w,rows[item.Device])
  if r.EvidenceContext==""{return AccountabilityReport{Status:"invalid_context",Rows:[]AccountabilityRow{},History:[]Acknowledgement{}}}
  if a,ok:=latest[item.Device];ok{
   delta:=CompareEvidenceDelta(w,a,rows[item.Device]);r.Delta=&delta
   triage:=TriageEvidenceDelta(delta);r.Triage=&triage
   r.Status="review_changed"
   switch {
   case a.RequestRevision!=r.RequestRevision:r.ChangeReason="request_changed"
   case a.Context!=r.Context:r.ChangeReason="reason_changed"
   case a.EvidenceContext=="":r.ChangeReason="legacy_evidence_context_unavailable"
   case a.EvidenceContext!=r.EvidenceContext:r.ChangeReason="evidence_changed"
   default:r.Status="acknowledged";v:=a;r.Current=&v
   }
  }
  advice:=AdviseFollowupCollection(rows[item.Device],r.Delta);r.Collection=&advice
  out.Rows=append(out.Rows,r)
 }
 return out
}

func AcknowledgeEscalation(w ClusterWorkspace,f FollowupReport,in AcknowledgeRequest,now time.Time)(ClusterWorkspace,int){
 if in.ExpectedRevision<0||!workspaceDeviceID.MatchString(in.Device)||in.RequestRevision<2||!validAckContext(in.Context)||!evidenceContextRE.MatchString(in.EvidenceContext)||!ownerLabel.MatchString(in.Owner){return w,422}
 report:=ReviewAccountability(w,f,now)
 if report.Status!="review_available"||report.Revision!=in.ExpectedRevision||report.Revision>=AccountabilityLimit{return w,409}
 for _,r:=range report.Rows{
  if r.Device!=in.Device{continue}
  if r.RequestRevision!=in.RequestRevision||r.Context!=in.Context||r.EvidenceContext!=in.EvidenceContext||(r.Current!=nil&&r.Current.Owner==in.Owner&&r.Current.Baseline!=nil){return w,409}
  next:=w
  next.Acknowledgements=append(append([]Acknowledgement{},w.Acknowledgements...),Acknowledgement{Baseline:captureEvidenceBaseline(followupRowForDevice(f,r.Device)),EvidenceContext:r.EvidenceContext,Revision:report.Revision+1,Device:in.Device,RequestRevision:in.RequestRevision,Context:in.Context,Owner:in.Owner,At:now.UTC()})
  if !ValidWorkspace(next,now){return w,409}
  return next,200
 }
 return w,409
}

func followupRowForDevice(f FollowupReport,device string) FollowupRow {
 for _,r:=range f.Rows{if r.Device==device{return r}}
 return FollowupRow{}
}
