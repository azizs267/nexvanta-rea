package restartknowledge

import "sort"

const HypothesisGapQueueLimit = 64

type HypothesisGapReview struct {
 Source string `json:"source_class"`
 Code uint32 `json:"code"`
 Device string `json:"device_id"`
 RequestRevision int `json:"request_revision"`
 Kind string `json:"review_kind"`
 CollectionKind string `json:"collection_kind,omitempty"`
 CollectionID int `json:"collection_id,omitempty"`
 Status string `json:"evidence_status"`
 Checks int `json:"referenced_checks"`
 CheckKinds []string `json:"check_kinds"`
 ActionRevisions []int `json:"reported_action_revisions"`
 rank int
}
type HypothesisGapQueue struct {
 Total int `json:"review_opportunities"`
 Omitted int `json:"omitted_opportunities"`
 Checks int `json:"referenced_checks"`
 ContextReviews int `json:"context_reviews"`
 Items []HypothesisGapReview `json:"items"`
 Limitation string `json:"limitation"`
}

// Called only after the complete input has passed fleet gap validation.
// Group by exact workspace, endpoint, request and collection kind (or manual
// check kind). Grouping is a review aid, not a merged collection request.
func buildHypothesisGapQueue(inputs []GapWorkspaceInput) HypothesisGapQueue {
 out:=HypothesisGapQueue{Items:[]HypothesisGapReview{},Limitation:"Review opportunities, not executable jobs or failure severity. Repeated checks share a row within the exact workspace and request; action revision references remain distinct. All checks still require confirmation."}
 for _,w:=range inputs{
  for _,e:=range w.Endpoints{
   r:=e.Confirmation
   base:=HypothesisGapReview{Source:w.Source,Code:w.Code,Device:e.Device,RequestRevision:e.RequestRevision,CheckKinds:[]string{},ActionRevisions:[]int{}}
   if r.Status!="additional_confirmation_required"{
    v:=base;v.Status=r.Status
    switch r.Status{case "invalid_context":v.Kind="validate_context";v.rank=0;case "evidence_context_unavailable":v.Kind="review_coverage";v.rank=1;default:v.Kind="review_selected_code_coverage";v.rank=8}
    out.Items=append(out.Items,v);out.ContextReviews++;continue
   }
   groups:=map[string]*HypothesisGapReview{}
   for _,h:=range r.Rows{
    for _,c:=range h.Checks{
     key:="collection:"+c.CollectionKind
     if c.CollectionKind==""{key="manual:"+c.Kind}
     v:=groups[key]
     if v==nil{
      item:=base;item.CollectionKind=c.CollectionKind;item.CollectionID=c.CollectionID;item.Status=c.Status
      switch c.Status{
      case "receipt_context_not_matched":item.Kind="reconcile_receipt";item.rank=2
      case "no_current_collection_requirement":item.Kind="review_missing_requirement";item.rank=3
      case "confirmation_evidence_pending":if c.CollectionID==0{item.Kind="review_unrequested_requirement";item.rank=4}else{item.Kind="review_tracked_collection";item.rank=5}
      case "manual_confirmation_required":item.Kind="review_manual_evidence";item.rank=6
      default:item.Kind="review_bounded_context";item.rank=7
      }
      v=&item;groups[key]=v
     }
     v.Checks++;out.Checks++
     found:=false;for _,k:=range v.CheckKinds{if k==c.Kind{found=true;break}};if !found{v.CheckKinds=append(v.CheckKinds,c.Kind)}
     if h.ActionRevision>0{found=false;for _,rev:=range v.ActionRevisions{if rev==h.ActionRevision{found=true;break}};if !found{v.ActionRevisions=append(v.ActionRevisions,h.ActionRevision)}}
    }
   }
   for _,v:=range groups{sort.Strings(v.CheckKinds);sort.Ints(v.ActionRevisions);out.Items=append(out.Items,*v)}
  }
 }
 sort.Slice(out.Items,func(i,j int)bool{a,b:=out.Items[i],out.Items[j];if a.rank!=b.rank{return a.rank<b.rank};if a.Checks!=b.Checks{return a.Checks>b.Checks};if a.Source!=b.Source{return a.Source<b.Source};if a.Code!=b.Code{return a.Code<b.Code};if a.Device!=b.Device{return a.Device<b.Device};if a.CollectionKind!=b.CollectionKind{return a.CollectionKind<b.CollectionKind};if len(a.CheckKinds)>0&&len(b.CheckKinds)>0{return a.CheckKinds[0]<b.CheckKinds[0]};return a.Kind<b.Kind})
 out.Total=len(out.Items);if out.Total>HypothesisGapQueueLimit{out.Omitted=out.Total-HypothesisGapQueueLimit;out.Items=out.Items[:HypothesisGapQueueLimit]}
 return out
}
