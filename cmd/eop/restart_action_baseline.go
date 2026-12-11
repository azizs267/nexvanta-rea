package main

import "time"

const restartBaselineLimit = 32

type RestartBaselineSignature struct {
 Code uint32 `json:"code"`
 BootRecord uint64 `json:"boot_record"`
 EvidenceRecords []uint64 `json:"evidence_records"`
}

type RestartActionBaseline struct {
 SourceClass string `json:"source_class"`
 CollectedAt time.Time `json:"collected_at"`
 ReceivedAt time.Time `json:"received_at"`
 Signatures []RestartBaselineSignature `json:"signatures"`
}

// Reuse the existing dossier, never derive a code from generic Event 41.
// An overflowing or inconsistent baseline is unavailable, not partial.
func restartBaselineRows(r *RestartInvestigationReport,after,before time.Time) ([]RestartBaselineSignature,bool) {
 out:=[]RestartBaselineSignature{}
 if r==nil||len(r.UnassignedRecords)!=0||(r.Status!="candidate_review"&&r.Status!="repeated_unexpected_candidates"){return out,false}
 seen:=map[uint64]bool{}
 for _,b:=range r.Boots{
  if !b.At.After(after)||b.At.After(before)||b.Classification!="bugcheck_associated"||b.SignatureStatus!="single_reported_code"||len(b.Signatures)!=1||len(b.BootRecords)!=1{continue}
  s:=b.Signatures[0]
  ids:=restartReviewRecords(s.RecordIDs)
  anchor:=b.BootRecords[0]
  if s.Code==0||anchor==0||seen[anchor]||len(ids)==0||len(ids)>restartBaselineLimit||len(out)>=restartBaselineLimit{return []RestartBaselineSignature{},false}
  seen[anchor]=true
  out=append(out,RestartBaselineSignature{Code:s.Code,BootRecord:anchor,EvidenceRecords:ids})
 }
 return out,true
}

func captureRestartActionBaseline(d Device,t MaintenanceTask,now time.Time)*RestartActionBaseline{
 if d.Disabled||d.Reliability==nil||t.Opening.Rule!="EW-RESTART"{return nil}
 q:=managementDeviceCoverage(d,now)
 if q[1]!=t.Opening.SourceClass||(q[1]!="native"&&q[1]!="synthetic"){return nil}
 r:=makeRestartInvestigation(d,UnifiedDiagnosticReport{Coverage:[]UnifiedDiagnosticCoverage{{Stream:"system",Status:q[1]}}},now)
 p:=d.Reliability
 rows,ok:=restartBaselineRows(r,p.Snapshot.CollectedAt.Add(-24*time.Hour-time.Nanosecond),p.Snapshot.CollectedAt)
 if !ok||len(rows)==0{return nil}
 b:=&RestartActionBaseline{SourceClass:q[1],CollectedAt:p.Snapshot.CollectedAt.UTC(),ReceivedAt:p.ReceivedAt.UTC(),Signatures:rows}
 if !validRestartActionBaseline(b,t.Opening.Rule,t.Opening.SourceClass,"record_action",now){return nil}
 return b
}

// A missing baseline is permitted for older state and unavailable capture.
// A supplied baseline must belong to the exact recorded action and source.
func validRestartActionBaseline(b *RestartActionBaseline,rule,source,action string,at time.Time)bool{
 if b==nil{return true}
 if rule!="EW-RESTART"||action!="record_action"||b.SourceClass!=source||(source!="native"&&source!="synthetic")||b.CollectedAt.IsZero()||b.ReceivedAt.IsZero()||b.CollectedAt.After(at)||b.ReceivedAt.After(at)||b.ReceivedAt.Before(b.CollectedAt)||len(b.Signatures)==0||len(b.Signatures)>restartBaselineLimit{return false}
 seen:=map[uint64]bool{}
 for _,s:=range b.Signatures{
  if s.Code==0||s.BootRecord==0||seen[s.BootRecord]||len(s.EvidenceRecords)==0||len(s.EvidenceRecords)>restartBaselineLimit{return false}
  seen[s.BootRecord]=true
  for i,id:=range s.EvidenceRecords{if id==0||(i>0&&id<=s.EvidenceRecords[i-1]){return false}}
 }
 return true
}

func compareRestartActionBaseline(d Device,r *RestartInvestigationReport,b *RestartActionBaseline,reviewed,now time.Time)(string,[]RestartBaselineSignature){
 empty:=[]RestartBaselineSignature{}
 if b==nil{return "baseline_unavailable",empty}
 if r==nil||r.SourceClass!=b.SourceClass||d.Reliability==nil{return "comparison_unavailable",empty}
 p:=d.Reliability
 if !p.Snapshot.CollectedAt.After(reviewed)||!p.ReceivedAt.After(reviewed)||p.Snapshot.CollectedAt.After(now)||p.ReceivedAt.After(now){return "comparison_unavailable",empty}
 rows,ok:=restartBaselineRows(r,reviewed,p.Snapshot.CollectedAt)
 if !ok{return "comparison_unavailable",empty}
 codes:=map[uint32]bool{}
 anchors:=map[uint64]bool{}
 for _,s:=range b.Signatures{codes[s.Code]=true;anchors[s.BootRecord]=true}
 matches:=[]RestartBaselineSignature{}
 for _,s:=range rows{if codes[s.Code]&&!anchors[s.BootRecord]{matches=append(matches,s)}}
 if len(matches)==0{return "no_matching_observation_unverified",matches}
 return "later_same_numeric_code_observed",matches
}
