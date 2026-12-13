package restartknowledge

import "time"

const CollectionHistoryLimit = 192

type CollectionRequest struct {
 ExpectedRevision int `json:"expected_revision"`
 Action string `json:"action"`
 CollectionID int `json:"collection_id"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 EvidenceContext string `json:"evidence_context"`
}

type CollectionEvent struct {
 Revision int `json:"revision"`
 CollectionID int `json:"collection_id"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 EvidenceContext string `json:"evidence_context"`
 Action string `json:"action"`
 At time.Time `json:"at"`
}

type TrackedCollection struct {
 EvidenceValidation *CollectionEvidenceReview `json:"evidence_validation,omitempty"`
 ReceiptReview *CollectionReceiptReview `json:"receipt_review,omitempty"`
 CollectionID int `json:"collection_id"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"kind"`
 EvidenceContext string `json:"opening_evidence_context"`
 OpenedAt time.Time `json:"opened_at"`
 UpdatedAt time.Time `json:"updated_at"`
 Stage string `json:"stage"`
 CurrentRequest bool `json:"current_request"`
 EvidenceChanged bool `json:"evidence_context_changed"`
 SystemSnapshotAvailable bool `json:"eligible_system_snapshot_available"`
}

type CollectionTracking struct {
 Status string `json:"status"`
 Revision int `json:"revision"`
 Requested int `json:"pending_receipt"`
 Received int `json:"pending_reported_review"`
 Reviewed int `json:"review_reported"`
 Gaps int `json:"gap_reported"`
 Superseded int `json:"superseded_requests"`
 Items []TrackedCollection `json:"items"`
 History []CollectionEvent `json:"history"`
 Limitation string `json:"limitation"`
}

func validCollectionKind(kind string) bool {
 return AdviseCollection([]string{kind}).Status!="invalid_input"
}

func collectionStage(stage,action string) string {
 switch action {
 case "report_received":if stage=="requested"{return "receipt_reported"}
 case "report_reviewed":if stage=="receipt_reported"{return "review_reported"}
 case "report_gap":if stage=="requested"||stage=="receipt_reported"{return "gap_reported"}
 }
 return ""
}

// Replay the bounded operator assertion log after base review validation.
func collectionHistory(w ClusterWorkspace,now time.Time)([]TrackedCollection,bool){
 items:=[]TrackedCollection{}
 if len(w.CollectionHistory)>CollectionHistoryLimit{return nil,false}
 index:=map[int]int{}
 type key struct{device string;request int;kind string}
 active:=map[key]int{}
 type contextKey struct{key;context string}
 seen:=map[contextKey]bool{}
 prev:=w.OpenedAt
 for i,e:=range w.CollectionHistory{
  if e.Revision!=i+1||e.At.Before(prev)||e.At.After(now)||e.RequestRevision<2||e.RequestRevision>w.Revision||!validCollectionKind(e.Kind)||!evidenceContextRE.MatchString(e.EvidenceContext){return nil,false}
  r:=w.Reviews[e.RequestRevision-2]
  if r.Device!=e.Device||r.Finding!="follow_up_requested"||e.At.Before(r.At){return nil,false}
  k:=key{e.Device,e.RequestRevision,e.Kind}
  if e.Action=="request"{
   ck:=contextKey{k,e.EvidenceContext}
   if e.CollectionID!=e.Revision||active[k]!=0||seen[ck]{return nil,false}
   active[k]=e.CollectionID;seen[ck]=true;index[e.CollectionID]=len(items)
   items=append(items,TrackedCollection{CollectionID:e.CollectionID,Device:e.Device,RequestRevision:e.RequestRevision,Kind:e.Kind,EvidenceContext:e.EvidenceContext,OpenedAt:e.At,UpdatedAt:e.At,Stage:"requested"})
  }else{
   j,ok:=index[e.CollectionID];if !ok{return nil,false}
   v:=&items[j]
   if active[k]!=e.CollectionID||v.Device!=e.Device||v.RequestRevision!=e.RequestRevision||v.Kind!=e.Kind||v.EvidenceContext!=e.EvidenceContext{return nil,false}
   stage:=collectionStage(v.Stage,e.Action);if stage==""{return nil,false}
   v.Stage=stage;v.UpdatedAt=e.At
   if stage=="review_reported"||stage=="gap_reported"{delete(active,k)}
  }
  prev=e.At
 }
 return items,true
}

func ReviewCollectionTracking(w ClusterWorkspace,f FollowupReport,now time.Time) CollectionTracking {
 out:=CollectionTracking{Status:"invalid_context",Items:[]TrackedCollection{},History:[]CollectionEvent{},Limitation:"Operator-reported evidence requests, receipts and reviews only. Snapshot availability is independently recomputed; it does not prove collection fulfilled a request. No raw uploads, remote jobs, verified validation or repair. Superseded follow-up requests retain history and cannot be modified."}
 summary:=SummarizeFleetOutcomes([]OutcomeInput{{Workspace:w,Followups:f}},now)
 if summary.Status!="review_available"&&summary.Status!="no_followup_requests"{return out}
 items,ok:=collectionHistory(w,now);if !ok{return out}
 rows:=map[string]FollowupRow{};for _,r:=range f.Rows{rows[r.Device]=r}
 out.Status="no_collection_requests";out.Revision=len(w.CollectionHistory)
 out.History=append(out.History,w.CollectionHistory...)
 for i:=range items{
  v:=&items[i];r,ok:=rows[v.Device]
  v.CurrentRequest=ok&&r.RequestRevision==v.RequestRevision
  if ok{v.EvidenceChanged=v.EvidenceContext!=evidenceContext(w,r);v.SystemSnapshotAvailable=r.EvidenceGeneration!=""}
  if !v.CurrentRequest{out.Superseded++;continue}
  switch v.Stage{case "requested":out.Requested++;case "receipt_reported":out.Received++;case "review_reported":out.Reviewed++;case "gap_reported":out.Gaps++}
 }
 out.Items=items;if len(items)>0{out.Status="review_available"}
 return out
}

func ChangeCollectionTracking(w ClusterWorkspace,f FollowupReport,in CollectionRequest,now time.Time)(ClusterWorkspace,int){
 if in.ExpectedRevision<0||!workspaceDeviceID.MatchString(in.Device)||in.RequestRevision<2||!validCollectionKind(in.Kind)||!evidenceContextRE.MatchString(in.EvidenceContext){return w,422}
 switch in.Action{case "request":if in.CollectionID!=0{return w,422};case "report_received","report_reviewed","report_gap":if in.CollectionID<1{return w,422};default:return w,422}
 report:=ReviewCollectionTracking(w,f,now)
 if report.Status=="invalid_context"||report.Revision!=in.ExpectedRevision||report.Revision>=CollectionHistoryLimit{return w,409}
 row:=followupRowForDevice(f,in.Device)
 if row.Device!=in.Device||row.RequestRevision!=in.RequestRevision||row.Status=="device_unavailable"{return w,409}
 id:=in.CollectionID
 if in.Action=="request"{
  allowed:=false
  for _,r:=range ReviewAccountability(w,f,now).Rows{
   if r.Device!=in.Device||r.RequestRevision!=in.RequestRevision||r.EvidenceContext!=in.EvidenceContext||r.Collection==nil{continue}
   for _,a:=range r.Collection.Items{if a.Kind==in.Kind{allowed=true}}
  }
  if !allowed{return w,409};id=report.Revision+1
 }else{
  found:=false
  for _,v:=range report.Items{if v.CollectionID==id&&v.Device==in.Device&&v.RequestRevision==in.RequestRevision&&v.Kind==in.Kind&&v.EvidenceContext==in.EvidenceContext&&v.CurrentRequest&&collectionStage(v.Stage,in.Action)!=""{found=true}}
  if !found{return w,409}
 }
 next:=w
 next.CollectionHistory=append(append([]CollectionEvent{},w.CollectionHistory...),CollectionEvent{Revision:report.Revision+1,CollectionID:id,Device:in.Device,RequestRevision:in.RequestRevision,Kind:in.Kind,EvidenceContext:in.EvidenceContext,Action:in.Action,At:now.UTC()})
 if !ValidWorkspace(next,now){return w,409}
 return next,200
}
