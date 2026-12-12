package restartknowledge

import (
 "strings"
 "testing"
)

func TestAnswerReliability(t *testing.T){
 for _,v:=range []struct{issue,check string}{{"EW-CPU","CPU usage"},{"EW-RAM","working sets"},{"EW-APP","application event"}}{t.Run(v.issue,func(t *testing.T){r:=AnswerReliability(v.issue,"current",true,"review_current_signal","",nil);if r.Status!="answered"||len(r.Checks)!=1||!strings.Contains(r.Checks[0],v.check)||!strings.Contains(r.Answer,"unknown"){t.Fatal(r)}})}
 for _,v:=range []struct{name,q string;enabled bool;current,history string;kinds []string;want string;n int}{
  {"disabled","next-checks",false,"review_current_signal","review_available",[]string{"review_persistent_signal"},"disabled_history_only",0},
  {"stale","next-checks",true,"current_evidence_unavailable","review_available",[]string{"review_persistent_signal"},"evidence_unavailable",2},
  {"quiet","current",true,"no_current_signal_unverified","",nil,"answered",1},
  {"pending","current",true,"reassessment_incomplete","",nil,"evidence_unavailable",1},
  {"missing","current",true,"incident_not_retained","",nil,"evidence_unavailable",1},
  {"history","maintenance-history",true,"review_current_signal","review_available",[]string{"review_later_persistence","review_later_persistence","obtain_missing_observation"},"answered",2},
  {"empty history","next-checks",true,"review_current_signal","no_retained_history",nil,"evidence_unavailable",1},
  {"invalid history","next-checks",true,"review_current_signal","review_available",[]string{"private payload"},"evidence_unavailable",0},
  {"invalid state","current",true,"private payload","",nil,"evidence_unavailable",0},
  {"inconsistent","next-checks",true,"review_current_signal","review_available",nil,"evidence_unavailable",0},
  {"unsupported","execute",true,"review_current_signal","",nil,"unsupported_question",0},
 }{t.Run(v.name,func(t *testing.T){r:=AnswerReliability("EW-CPU",v.q,v.enabled,v.current,v.history,v.kinds);if r.Status!=v.want||len(r.Checks)!=v.n||r.Checks==nil||strings.Contains(r.Answer,"private payload"){t.Fatal(r)}})}
 for _,issue:=range []string{"EW-RESTART","CVE-2026-1234","unknown"}{if ValidReliabilityQuestion(issue,"current"){t.Fatal(issue)}}
}
