package restartknowledge

import (
 "testing"
 "time"
)

func TestHypothesisConfirmation(t *testing.T){
 n:=time.Date(2026,12,13,22,0,0,0,time.UTC);c:=n.Add(-time.Minute)
 in:=HypothesisContextInput{Source:"native",Resolved:true,Boots:[]HypothesisBoot{{1,159},{2,159}},Patterns:[]HypothesisPattern{{"prior_sustained_cpu",[]uint64{1,2}}},Maintenance:[]HypothesisMaintenance{{3,[]uint64{2}}}}
 e:=ReviewSelectedHypothesisEvidence(in,159,[]SelectedBootEvidence{{1,c.Add(-time.Hour),[]uint64{11},nil},{2,c,[]uint64{12},&SelectedUpdateEvidence{c.Add(-30*time.Minute),[]uint64{20},[]uint64{1}}}},c,n,n)
 rows:=[]ConfirmationCollection{{Kind:"system_marker_time",Status:"supported_for_bounded_review",Stage:"receipt_reported",ID:1,CollectedAt:&c,ReceivedAt:&n,Code:159,MatchingBoots:2,ValidationStatus:"selected_code_references_available"},{Kind:"crash_metadata",Status:"manual_review_required",Stage:"review_reported",ID:2},{Kind:"resource_coverage",Status:"not_requested"}}
 r:=ReviewHypothesisConfirmation(e,rows,n)
 if r.Status!="additional_confirmation_required"||len(r.Rows)!=5||r.Checks!=11||r.BoundedContext!=5||r.Rows[0].Checks[1].Status!="confirmation_evidence_pending"||r.Rows[4].Checks[1].Status!="manual_confirmation_required"{t.Fatal(r)}
 for _,tc:=range []struct{name string;change func(*SelectedHypothesisEvidence,*[]ConfirmationCollection);status string;bounded int}{
  {"other code receipt",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){(*v)[0].Code=292},"additional_confirmation_required",0},
  {"different snapshot",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){at:=c.Add(-time.Second);(*v)[0].CollectedAt=&at},"additional_confirmation_required",0},
  {"mismatched count",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){(*v)[0].MatchingBoots=1},"additional_confirmation_required",0},
  {"duplicate kind",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){*v=append(*v,(*v)[0])},"invalid_context",0},
  {"duplicate collection ID",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){(*v)[1].ID=1},"invalid_context",0},
  {"unrequested reported stage",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){(*v)[2].Stage="review_reported"},"invalid_context",0},
  {"wrong hypothesis code",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){e.Hypotheses.Items[0].Code=292},"invalid_context",0},
  {"wrong boot reference",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){e.Hypotheses.Items[0].BootRecords=[]uint64{99}},"invalid_context",0},
  {"omitted count mismatch",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){e.Hypotheses.Omitted++},"invalid_context",0},
  {"stale snapshot",func(e *SelectedHypothesisEvidence,v *[]ConfirmationCollection){at:=n.Add(-16*time.Minute);e.CollectedAt=&at},"invalid_context",0},
 }{t.Run(tc.name,func(t *testing.T){v:=e;h:=*e.Hypotheses;h.Items=append([]ContextHypothesis{},h.Items...);v.Hypotheses=&h;cs:=append([]ConfirmationCollection{},rows...);tc.change(&v,&cs);got:=ReviewHypothesisConfirmation(v,cs,n);if got.Status!=tc.status||got.BoundedContext!=tc.bounded||tc.status=="invalid_context"&&len(got.Rows)!=0{t.Fatal(got)}})}
 absent:=ReviewSelectedHypothesisEvidence(in,292,nil,c,n,n)
 if v:=ReviewHypothesisConfirmation(absent,nil,n);v.Status!="selected_code_not_observed_unverified"||v.Checks!=0{t.Fatal(v)}
 missing:=EmptySelectedHypothesisEvidence("native",159,"eligible_same_source_snapshot_unavailable")
 if v:=ReviewHypothesisConfirmation(missing,nil,n);v.Status!="evidence_context_unavailable"||len(v.Rows)!=0{t.Fatal(v)}
}
