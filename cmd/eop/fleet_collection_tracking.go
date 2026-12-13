package main

import (
 "net/http"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

func applyFleetCollectionTracking(s State,sel restartknowledge.ClusterSelector,in restartknowledge.CollectionRequest,now time.Time)(State,*restartknowledge.CollectionTracking,int){
 i,ok:=workspaceIndex(s,sel,now)
 if !ok||i<0||len(s.Devices)>restartknowledge.PeerSignatureLimit{return s,nil,409}
 d,ok:=s.Devices[in.Device]
 if !ok||d.Disabled||d.ID!=in.Device||!uuidRE.MatchString(in.Device){return s,nil,409}
 w:=s.ClusterWorkspaces[i]
 f:=makeWorkspaceFollowups(s,w,now)
 changed,code:=restartknowledge.ChangeCollectionTracking(w,f,in,now)
 if code!=200{return s,nil,code}
 next:=s
 next.ClusterWorkspaces=append([]restartknowledge.ClusterWorkspace{},s.ClusterWorkspaces...)
 next.ClusterWorkspaces[i]=changed
 out:=restartknowledge.ReviewCollectionTracking(changed,f,now)
 return next,&out,200
}

func (a *app) changeFleetCollectionTracking(w http.ResponseWriter,r *http.Request){
 if !a.admin(w,r){return}
 if r.Header.Get("Origin")!=""||r.Header.Get("Sec-Fetch-Site")!=""{fail(w,403,"browser mutation not supported");return}
 sel,ok:=workspaceSelector(w,r);if !ok{return}
 var in restartknowledge.CollectionRequest
 if !decode(w,r,&in){return}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 next,out,code:=applyFleetCollectionTracking(a.s.s,sel,in,time.Now().UTC())
 if code!=200{fail(w,code,"collection tracking request rejected");return}
 if a.s.save(next)!=nil{fail(w,503,"collection tracking persistence unavailable");return}
 jsonOut(w,200,out)
}
