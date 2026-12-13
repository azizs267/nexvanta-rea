package restartknowledge

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "regexp"
 "time"
)

const GapDispositionLimit = 384
var gapDispositionDevice = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var gapDispositionContext = regexp.MustCompile(`^[0-9a-f]{64}$`)

type GapDispositionTarget struct {
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"target_kind"`
 Context string `json:"review_context"`
}
type GapDispositionRequest struct {
 ExpectedRevision int `json:"expected_revision"`
 GapDispositionTarget
 Decision string `json:"decision"`
}
type GapDispositionEvent struct {
 Revision int `json:"revision"`
 GapDispositionTarget
 Decision string `json:"decision"`
 At time.Time `json:"at"`
}
type gapDispositionKey struct { Device string; RequestRevision int; Kind string }
func (t GapDispositionTarget) key() gapDispositionKey { return gapDispositionKey{t.Device,t.RequestRevision,t.Kind} }
func validGapDisposition(in GapDispositionRequest) bool {
 if in.ExpectedRevision<0||!gapDispositionDevice.MatchString(in.Device)||in.RequestRevision<2||in.RequestRevision>65||!gapDispositionContext.MatchString(in.Context){return false}
 switch in.Kind{case "context","system_marker_time","crash_metadata","resource_coverage","application_coverage","maintenance_baseline","verified_update_identity":default:return false}
 switch in.Decision{case "reviewed_gap","followup_required","manual_review_required","deferred_review":return true}
 return false
}
func replayGapDispositions(history []GapDispositionEvent,opened,now time.Time)(map[gapDispositionKey]GapDispositionEvent,bool){
 if opened.IsZero()||now.IsZero()||opened.After(now)||len(history)>GapDispositionLimit{return nil,false}
 out:=map[gapDispositionKey]GapDispositionEvent{};prev:=opened
 for i,e:=range history{
  if e.Revision!=i+1||e.At.Before(prev)||e.At.After(now)||!validGapDisposition(GapDispositionRequest{0,e.GapDispositionTarget,e.Decision}){return nil,false}
  if old,ok:=out[e.key()];ok&&old.Context==e.Context&&old.Decision==e.Decision{return nil,false}
  out[e.key()]=e;prev=e.At
 }
 return out,true
}
func appendGapDisposition(history []GapDispositionEvent,targets []GapDispositionTarget,in GapDispositionRequest,opened,now time.Time)([]GapDispositionEvent,int){
 if !validGapDisposition(in){return history,422}
 if in.ExpectedRevision!=len(history)||len(history)>=GapDispositionLimit{return history,409}
 allowed:=false;for _,t:=range targets{if t==in.GapDispositionTarget{allowed=true;break}}
 if !allowed{return history,409}
 next:=append(append([]GapDispositionEvent{},history...),GapDispositionEvent{len(history)+1,in.GapDispositionTarget,in.Decision,now.UTC()})
 if _,ok:=replayGapDispositions(next,opened,now);!ok{return history,409}
 return next,200
}

// Bind the grouped review to the entire current endpoint evidence projection,
// including exact snapshot/marker identities and collection readiness metadata.
func gapDispositionFingerprint(row HypothesisGapReview,evidence any) string {
 b,err:=json.Marshal(struct{Row HypothesisGapReview; Evidence any}{row,evidence})
 if err!=nil{return ""};sum:=sha256.Sum256(b);return hex.EncodeToString(sum[:])
}
