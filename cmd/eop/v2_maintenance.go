package main

import (
 "context"
 "database/sql"
 "errors"
 "time"
)

type V2MaintenanceReassessment struct{
 Rule string `json:"rule"`
 Revision int `json:"revision"`
 ActionAt time.Time `json:"action_at"`
 ActionGeneration int64 `json:"action_generation"`
 BaselineReceipt string `json:"baseline_receipt"`
 CurrentReceipt string `json:"current_receipt,omitempty"`
 Outcome string `json:"outcome"`
}
func v2MaintenanceOutcome(d Device,class string,now time.Time,early EarlyWarningReport,refs []V2EvidenceReference,v V2MaintenanceReassessment)V2MaintenanceReassessment{
 v.Outcome="evidence_unavailable"
 if d.Disabled || v.ActionAt.IsZero() || v.ActionAt.After(now) || (class!="native" && class!="synthetic"){return v}
 stream:=""
 switch v.Rule{case "EW-RESTART":stream="system";case "EW-APP":stream="application";case "EW-CPU","EW-RAM":stream="performance";default:return v}
 for _,r:=range refs{
  if r.Stream!=stream{continue}
  if r.Source!=evidenceSource(stream,class){return v}
  v.CurrentReceipt=r.ReceiptID
  if r.ReceiptID==v.BaselineReceipt || !r.CollectedAt.After(v.ActionAt) || !r.AcceptedAt.After(v.ActionAt){
   v.Outcome="awaiting_post_action_evidence";return v
  }
  task:=MaintenanceTask{Opening:EarlyWarningSignal{Rule:v.Rule,SourceClass:class},Stage:"awaiting_reassessment",ActionAt:&v.ActionAt}
  v.Outcome=maintenanceReassessment(d,task,early.Signals,early.Coverage,now)
  if v.Outcome=="awaiting_post_action_observation"{v.Outcome="awaiting_post_action_evidence"}
  return v
 }
 return v
}
func readV2Maintenance(ctx context.Context,tx *sql.Tx,tenant,class string,d Device,now time.Time,early EarlyWarningReport,refs []V2EvidenceReference)([]V2MaintenanceReassessment,error){
 out:=[]V2MaintenanceReassessment{}
 if d.Disabled{return out,nil}
 rows,e:=tx.QueryContext(ctx,`SELECT rule,revision,action_at,action_generation,baseline_receipt::text FROM nexvanta.warning_action_baselines($1::uuid,$2::uuid,$3)`,tenant,d.ID,class)
 if e!=nil{return nil,errors.New("maintenance baseline unavailable")}
 defer rows.Close()
 seen:=map[string]bool{}
 for rows.Next(){
  var v V2MaintenanceReassessment
  if e=rows.Scan(&v.Rule,&v.Revision,&v.ActionAt,&v.ActionGeneration,&v.BaselineReceipt);e!=nil{return nil,errors.New("invalid maintenance baseline")}
  if len(out)>=4 || seen[v.Rule] || v.Revision<1 || v.Revision>32 || v.ActionGeneration<1 || !uuidRE.MatchString(v.BaselineReceipt) || v.ActionAt.IsZero() || v.ActionAt.After(now){return nil,errors.New("invalid maintenance baseline")}
  switch v.Rule{case "EW-RESTART","EW-APP","EW-CPU","EW-RAM":default:return nil,errors.New("invalid maintenance rule")}
  seen[v.Rule]=true
  out=append(out,v2MaintenanceOutcome(d,class,now,early,refs,v))
 }
 if rows.Err()!=nil{return nil,errors.New("maintenance baseline read failed")}
 return out,nil
}
