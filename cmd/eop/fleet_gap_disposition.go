package main

import (
 "net/http"
 "time"
 "eop.local/s1lab/internal/restartknowledge"
)

func applyFleetGapDisposition(s State,sel restartknowledge.ClusterSelector,in restartknowledge.GapDispositionRequest,now time.Time)(State,*restartknowledge.GapDispositionReport,int){
 i,ok:=workspaceIndex(s,sel,now)
 if !ok||i<0||len(s.Devices)>restartknowledge.PeerSignatureLimit{return s,nil,409}
 w:=s.ClusterWorkspaces[i]
 // Recompute all context under the same store lock as the mutation.
 r:=workspaceReport(s,sel,now)
 if r.Followups==nil||r.DiagnosticReport==nil{return s,nil,409}
 changed,code:=restartknowledge.ChangeGapDisposition(w,*r.Followups,*r.DiagnosticReport,in,now)
 if code!=200{return s,nil,code}
 next:=s
 next.ClusterWorkspaces=append([]restartknowledge.ClusterWorkspace{},s.ClusterWorkspaces...)
 next.ClusterWorkspaces[i]=changed
 out:=restartknowledge.ReviewGapDispositions(changed,*r.Followups,*r.DiagnosticReport,now)
 if out.Status=="invalid_context"{return s,nil,409}
 return next,&out,200
}

func (a *app) changeFleetGapDisposition(w http.ResponseWriter,r *http.Request){
 if !a.admin(w,r){return}
 if r.Header.Get("Origin")!=""||r.Header.Get("Sec-Fetch-Site")!=""{fail(w,403,"browser mutation not supported");return}
 sel,ok:=workspaceSelector(w,r);if !ok{return}
 var in restartknowledge.GapDispositionRequest
 if !decode(w,r,&in){return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 next,out,code:=applyFleetGapDisposition(a.s.s,sel,in,time.Now().UTC())
 if code!=200{fail(w,code,"evidence gap decision rejected");return}
 if a.s.save(next)!=nil{fail(w,503,"evidence gap decision persistence unavailable");return}
 jsonOut(w,200,out)
}
