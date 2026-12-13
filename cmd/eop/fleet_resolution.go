package main

import (
 "net/http"
 "time"
 "eop.local/s1lab/internal/restartknowledge"
)

func applyFleetResolution(s State,sel restartknowledge.ClusterSelector,in restartknowledge.ResolutionRequest,now time.Time)(State,*restartknowledge.ResolutionReport,int){
 i,ok:=workspaceIndex(s,sel,now)
 if !ok||i<0||len(s.Devices)>restartknowledge.PeerSignatureLimit{return s,nil,409}
 w:=s.ClusterWorkspaces[i]
 f:=makeWorkspaceFollowups(s,w,now)
 t:=makeCollectionTrackingReport(s,w,f,now)
 changed,code:=restartknowledge.ChangeResolutionTracking(w,f,t,in,now)
 if code!=200{return s,nil,code}
 next:=s
 next.ClusterWorkspaces=append([]restartknowledge.ClusterWorkspace{},s.ClusterWorkspaces...)
 next.ClusterWorkspaces[i]=changed
 out:=restartknowledge.ReviewResolutionTracking(changed,f,t,now)
 return next,&out,200
}

func (a *app) changeFleetResolution(w http.ResponseWriter,r *http.Request){
 if !a.admin(w,r){return}
 if r.Header.Get("Origin")!=""||r.Header.Get("Sec-Fetch-Site")!=""{fail(w,403,"browser mutation not supported");return}
 sel,ok:=workspaceSelector(w,r);if !ok{return}
 var in restartknowledge.ResolutionRequest
 if !decode(w,r,&in){return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 next,out,code:=applyFleetResolution(a.s.s,sel,in,time.Now().UTC())
 if code!=200{fail(w,code,"diagnostic re-investigation rejected");return}
 if a.s.save(next)!=nil{fail(w,503,"diagnostic re-investigation persistence unavailable");return}
 jsonOut(w,200,out)
}
