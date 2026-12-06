package managementqueue

import (
 "fmt"
 "testing"
 "time"
)

func TestIncidentPageContract(t *testing.T){
 at:=time.Date(2026,12,6,1,0,0,0,time.UTC)
 warning:=Incident{IncidentCursor:IncidentCursor{"synthetic","EW-RESTART"},Stage:"awaiting_reassessment",Revision:4,OpenedAt:at,State:"evaluated_recently",Observation:"no_signal_at_evaluation_unverified",Reassessment:"awaiting_post_action_window"}
 p,e:=makeIncidentPage(dev(1),"reliability",true,nil,[]Incident{warning})
 if e!=nil||len(p.Rows)!=1||p.Next!=nil{t.Fatal(p,e)}
 for _,mutate:=range []func(*Incident){
  func(r *Incident){r.Revision=33},
  func(r *Incident){r.Source="mixed"},
  func(r *Incident){r.Issue="EW-DISK"},
  func(r *Incident){r.Stage="resolved"},
  func(r *Incident){r.Observation="healthy"},
  func(r *Incident){r.State="report_stale"},
  func(r *Incident){r.Stage="acknowledged"},
 }{bad:=warning;mutate(&bad);if _,e=makeIncidentPage(dev(1),"reliability",true,nil,[]Incident{bad});e==nil{t.Fatal("invalid incident accepted",bad)}}
 if _,e=makeIncidentPage(dev(1),"reliability",true,nil,[]Incident{warning,warning});e==nil{t.Fatal("duplicate accepted")}
 if _,e=makeIncidentPage(dev(1),"reliability",false,nil,[]Incident{warning});e==nil{t.Fatal("disabled target shown current")}
 rows:=make([]Incident,50)
 for i:=range rows{rows[i]=Incident{IncidentCursor:IncidentCursor{"native",fmt.Sprintf("CVE-2099-%04d",1000+i)},Stage:"proposed",OpenedAt:at,State:"evaluated_recently",Observation:"potential_match_at_evaluation",Reassessment:"not_requested"}}
 p,e=makeIncidentPage(dev(1),"security",true,nil,rows)
 if e!=nil||p.Next==nil||*p.Next!=rows[49].IncidentCursor{t.Fatal(p,e)}
 if _,e=makeIncidentPage(dev(1),"security",true,p.Next,rows);e==nil{t.Fatal("repeated page accepted")}
 empty,e:=makeIncidentPage(dev(1),"security",true,p.Next,nil);if e!=nil||empty.Rows==nil||empty.Next!=nil{t.Fatal(empty,e)}
}
