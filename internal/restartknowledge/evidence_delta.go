package restartknowledge

import (
 "strconv"
 "time"
)

// EvidenceBaseline retains the bounded server projection used for the existing
// fingerprint. It contains no raw event payloads or snapshot contents.
type EvidenceBaseline struct {
 Row FollowupRow `json:"row"`
 Generation string `json:"system_generation,omitempty"`
}

type EvidenceDeltaItem struct {
 Kind string `json:"kind"`
 Before string `json:"before"`
 After string `json:"after"`
}

type EvidenceDelta struct {
 Status string `json:"status"`
 Code uint32 `json:"selected_code"`
 Changes []EvidenceDeltaItem `json:"changes"`
 Limitation string `json:"limitation"`
}

func captureEvidenceBaseline(r FollowupRow) *EvidenceBaseline {
 b:=&EvidenceBaseline{Row:r,Generation:r.EvidenceGeneration}
 b.Row.EvidenceGeneration=""
 if r.SignatureReview!=nil{v:=*r.SignatureReview;b.Row.SignatureReview=&v}
 if r.ActionReview.ActionAt!=nil{v:=*r.ActionReview.ActionAt;b.Row.ActionReview.ActionAt=&v}
 if r.ActionReview.ReviewedAt!=nil{v:=*r.ActionReview.ReviewedAt;b.Row.ActionReview.ReviewedAt=&v}
 return b
}

// A legacy acknowledgement has no projection. Do not reconstruct it from
// current telemetry. New projections must match their stored fingerprint.
func validEvidenceBaseline(w ClusterWorkspace,a Acknowledgement) bool {
 b:=a.Baseline
 if b==nil{return true}
 r:=b.Row
 if r.Device!=a.Device||r.RequestRevision!=a.RequestRevision||!r.RequestedAt.Equal(w.Reviews[a.RequestRevision-2].At)||len(b.Generation)>128||r.EvidenceGeneration!=""{return false}
 count:=0
 for _,v:=range w.Reviews[:a.RequestRevision-1]{if v.Device==r.Device&&v.Finding=="follow_up_requested"{count++}}
 if r.Requests!=count{return false}
 if r.ActionReview.ActionAt!=nil&&r.ActionReview.ActionAt.After(a.At)||r.ActionReview.ReviewedAt!=nil&&r.ActionReview.ReviewedAt.After(a.At){return false}
 c:=OutcomeCounts{}
 if !countOutcome(&c,r)||!validEscalationCounts(c,1){return false}
 if ackContext(WorkspaceEscalationItem{Reasons:escalationReasons(c)})!=a.Context{return false}
 r.EvidenceGeneration=b.Generation
 return evidenceContext(w,r)==a.EvidenceContext
}

func CompareEvidenceDelta(w ClusterWorkspace,a Acknowledgement,r FollowupRow) EvidenceDelta {
 out:=EvidenceDelta{Status:"baseline_unavailable",Code:w.Code,Changes:[]EvidenceDeltaItem{},Limitation:"Compares retained acknowledgement projection with current eligible evidence. Counts refer to bounded selected-code observations, not newly proven failures or repair effectiveness. Snapshot generation changes alone do not establish a new failure."}
 if a.Baseline==nil{return out}
 old:=a.Baseline.Row
 out.Status="unchanged"
 add:=func(kind,before,after string){if before!=after{out.Changes=append(out.Changes,EvidenceDeltaItem{kind,before,after})}}
 number:=strconv.Itoa
 stamp:=func(t *time.Time)string{if t==nil{return "unavailable"};return t.UTC().Format(time.RFC3339Nano)}
 add("request_revision",number(old.RequestRevision),number(r.RequestRevision))
 if a.Baseline.Generation!=r.EvidenceGeneration{
  before,after:="eligible","eligible_new_generation"
  if a.Baseline.Generation==""{before="unavailable";after="eligible"}
  if r.EvidenceGeneration==""{after="unavailable"}
  add("system_snapshot",before,after)
 }
 add("task_context",old.Status,r.Status)
 add("task_identity",old.TaskID,r.TaskID)
 add("task_revision",number(old.TaskRevision),number(r.TaskRevision))
 add("task_stage",old.Stage,r.Stage)
 add("rule_reassessment",old.Reassessment,r.Reassessment)
 add("action_status",old.ActionReview.Status,r.ActionReview.Status)
 add("action_basis",old.ActionReview.Basis,r.ActionReview.Basis)
 add("action_revision",number(old.ActionReview.ActionRevision),number(r.ActionReview.ActionRevision))
 add("action_time",stamp(old.ActionReview.ActionAt),stamp(r.ActionReview.ActionAt))
 add("review_time",stamp(old.ActionReview.ReviewedAt),stamp(r.ActionReview.ReviewedAt))
 add("action_outcome",old.ActionReview.Outcome,r.ActionReview.Outcome)
 signature:=func(v *FollowupSignatureReview)(string,string){if v==nil{return "not_available","unavailable"};return v.Status,number(v.MatchingObservations)}
 bs,bn:=signature(old.SignatureReview);cs,cn:=signature(r.SignatureReview)
 add("selected_code_status",bs,cs)
 add("selected_code_observation_count",bn,cn)
 if len(out.Changes)>0{out.Status="changes_observed"}else if a.EvidenceContext!=evidenceContext(w,r){out.Status="other_projection_change"}
 return out
}
