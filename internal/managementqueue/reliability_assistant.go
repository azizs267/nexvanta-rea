package managementqueue

import (
 "context"
 "database/sql"
 "errors"
 "net/url"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func reliabilityAssistantLink(device,source,issue,question string)string{
 return dashboardLink("reliability-assistant","reliability",device,source,issue)+"&question="+url.QueryEscape(question)
}

func makeReliabilityAnswer(p IncidentPage,h History,q string)(restartknowledge.ReliabilityAnswer,error){
 if p.Device!=h.Device||p.Kind!="reliability"||h.Kind!="reliability"||p.Enabled!=h.Enabled||p.Next!=nil||!validIncidentKey(h.Kind,h.IncidentCursor)||!restartknowledge.ValidReliabilityQuestion(h.Issue,q){return restartknowledge.ReliabilityAnswer{},errors.New("inconsistent reliability scope")}
 var incident *Incident
 for _,r:=range p.Rows{
  if r.IncidentCursor!=h.IncidentCursor{continue}
  if incident!=nil{return restartknowledge.ReliabilityAnswer{},errors.New("duplicate incident")}
  v:=r;incident=&v
 }
 current:=restartknowledge.CurrentReview(h.Enabled,false,"","","")
 if incident!=nil{
  for _,row:=range h.Rows{if row.Revision>incident.Revision{return restartknowledge.ReliabilityAnswer{},errors.New("history revision ahead of incident")}}
  current=restartknowledge.CurrentReview(h.Enabled,true,incident.State,incident.Observation,incident.Reassessment)
 }
 inputs:=make([]restartknowledge.ActionObservation,0,len(h.Rows))
 for _,r:=range h.Rows{inputs=append(inputs,restartknowledge.ActionObservation{Revision:r.Revision,Outcome:r.Outcome,ObservedAt:r.ObservedAt})}
 guidance:=restartknowledge.ReviewHistory(h.Enabled,inputs)
 kinds:=[]string{}
 for _,c:=range guidance.Checks{kinds=append(kinds,c.Kind)}
 return restartknowledge.AnswerReliability(h.Issue,q,h.Enabled,current.Kind,guidance.Status,kinds),nil
}

// ReadReliabilityAnswer reads current and historical evidence under one
// tenant-bound, repeatable-read snapshot. No new database privileges.
func ReadReliabilityAnswer(ctx context.Context,db *sql.DB,device string,key IncidentCursor,q string)(restartknowledge.ReliabilityAnswer,error){
 var empty restartknowledge.ReliabilityAnswer
 if db==nil||!devicePattern.MatchString(device)||!validIncidentKey("reliability",key)||!restartknowledge.ValidReliabilityQuestion(key.Issue,q){return empty,errors.New("invalid reliability scope")}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 tx,e:=db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true});if e!=nil{return empty,errors.New("reliability review unavailable")};defer tx.Rollback()
 var allowed bool;if e=tx.QueryRowContext(ctx,authorizationSQL).Scan(&allowed);e!=nil||!allowed{return empty,errors.New("bound manager or technician login required")}
 var enabled bool;if e=tx.QueryRowContext(ctx,"SELECT enabled FROM nexvanta.endpoint WHERE tenant_id=nexvanta.session_tenant() AND device_id=$1::uuid",device).Scan(&enabled);e!=nil{return empty,errors.New("endpoint unavailable")}
 p,e:=readIncidentSnapshot(ctx,tx,device,"reliability",nil,enabled);if e!=nil{return empty,e}
 h,e:=readHistorySnapshot(ctx,tx,device,"reliability",key,enabled);if e!=nil{return empty,e}
 out,e:=makeReliabilityAnswer(p,h,q);if e!=nil{return empty,e}
 if tx.Commit()!=nil{return empty,errors.New("reliability snapshot unavailable")};return out,nil
}
