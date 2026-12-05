package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSecuritySLABoundariesAndSeverity(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	v:=s.SecurityIncidents[0]
	v.Severity="high"
	r:=makeSecuritySLAIncident(v,n.Add(time.Hour-time.Second))
	if r.Status!="within_targets" || r.Deadlines[0].Status!="pending" { t.Fatal(r) }
	r=makeSecuritySLAIncident(v,n.Add(time.Hour))
	if r.Status!="overdue" || r.Deadlines[0].Status!="overdue" || r.Deadlines[1].Status!="pending" { t.Fatal(r) }
	r=makeSecuritySLAIncident(v,n.Add(24*time.Hour))
	for _,d:=range r.Deadlines { if d.Status!="overdue" { t.Fatal(r) } }
	v.Severity="warning"
	r=makeSecuritySLAIncident(v,n.Add(24*time.Hour))
	if r.Deadlines[0].Status!="overdue" || r.Deadlines[1].Status!="overdue" || r.Deadlines[2].Status!="pending" { t.Fatal(r) }
	if r=makeSecuritySLAIncident(v,n.Add(-time.Second));r.Status!="invalid_evidence" { t.Fatal(r) }
}

func TestSecuritySLACompletedMilestones(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	s.SecurityIncidents[0].Severity="high"
	id:=s.SecurityIncidents[0].ID
	var code int
	s,_,code=applySecurityWorkflow(s,id,SecurityWorkflowRequest{0,"acknowledge","",""},n.Add(2*time.Hour))
	if code!=200 { t.Fatal(code) }
	s,_,code=applySecurityWorkflow(s,id,SecurityWorkflowRequest{1,"assign","team-1",""},n.Add(3*time.Hour))
	if code!=200 { t.Fatal(code) }
	now:=n.Add(25*time.Hour)
	r:=makeSecuritySLAReport(s,now)
	d:=r.Incidents[0].Deadlines
	if d[0].Status!="completed_late_under_current_policy" || d[1].Status!="completed_on_time" || d[2].Status!="overdue" || r.Unqueued!=1 { t.Fatal(r) }
	out,count,blocked:=queueSecuritySLA(s,now)
	if count!=1 || blocked || len(out.SecurityIncidents[0].SLAEvents)!=1 || out.Notifications[len(out.Notifications)-1].Kind!="sla_unresolved_overdue" || len(s.SecurityIncidents[0].SLAEvents)!=0 { t.Fatal(count,blocked,out) }
}

func TestSecuritySLADedupAndBackpressure(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	s.SecurityIncidents[0].Severity="high"
	s.Notifications=nil
	for i:=0;i<notificationLimit-1;i++ { s.Notifications=append(s.Notifications,Notification{ID:uuid(),Status:"pending"}) }
	now:=n.Add(25*time.Hour)
	out,count,blocked:=queueSecuritySLA(s,now)
	if count!=1 || !blocked || len(s.SecurityIncidents[0].SLAEvents)!=0 || len(out.SecurityIncidents[0].SLAEvents)!=1 || makeSecuritySLAReport(out,now).Unqueued!=2 { t.Fatal(count,blocked) }
	// Simulate pruning of already delivered records; durable incident markers
	// rather than the retained outbox prevent repeat escalation.
	out.Notifications=nil
	out,count,blocked=queueSecuritySLA(out,now.Add(time.Minute))
	if count!=2 || blocked || len(out.Notifications)!=2 || len(out.SecurityIncidents[0].SLAEvents)!=3 { t.Fatal(count,blocked,out) }
	out.Notifications=nil
	_,count,blocked=queueSecuritySLA(out,now.Add(2*time.Minute))
	if count!=0 || blocked || makeSecuritySLAReport(out,now.Add(2*time.Minute)).Unqueued!=0 { t.Fatal(count,blocked) }
}

func TestSecuritySLABatchAndSource(t *testing.T) {
	n:=time.Now().UTC()
	s:=securityWorkflowFixture(t,n)
	v:=s.SecurityIncidents[0]
	v.Severity="high"
	v.SLAEvents=nil
	s.SecurityIncidents=nil
	s.Notifications=nil
	for i:=0;i<7;i++ {
		x:=v;x.ID=uuid()
		if i%2==0 { x.Source=advisoryCurated }
		s.SecurityIncidents=append(s.SecurityIncidents,x)
	}
	out,count,blocked:=queueSecuritySLA(s,n.Add(25*time.Hour))
	if count!=securitySLABatch || blocked || makeSecuritySLAReport(out,n.Add(25*time.Hour)).Unqueued!=5 { t.Fatal(count,blocked) }
	sources:=map[string]bool{}
	for _,item:=range out.Notifications { sources[item.Source]=true }
	if !sources[advisoryCurated] || !sources[sourceFixture] { t.Fatal(sources) }
}

func TestSecuritySLAPersistenceAPIAndPayload(t *testing.T) {
	dir,a,server,c,_:=lab(t)
	n:=time.Now().UTC()
	seed:=securityWorkflowFixture(t,n.Add(-2*time.Hour))
	seed.SecurityIncidents[0].Severity="high"
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.SecurityIncidents=seed.SecurityIncidents
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	count,blocked,e:=runSecuritySLAScan(a.s,n)
	if e!=nil || blocked || count!=1 { t.Fatal(count,blocked,e) }
	st,e:=loadStore(dir)
	if e!=nil || len(st.s.SecurityIncidents[0].SLAEvents)!=1 || len(st.s.Notifications)!=1 { t.Fatal(e) }
	item:=st.s.Notifications[0]
	receiver:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		var b map[string]any
		if json.NewDecoder(r.Body).Decode(&b)!=nil || b["scope"]!="security_sla" || b["rule"]!=securitySLARule || b["due_at"]==nil || b["device_id"]!=nil || b["assignee"]!=nil || b["devices_with_potential_match"]!=nil || r.Header.Get("Idempotency-Key")!=item.ID { t.Error(b) }
		w.WriteHeader(204)
	}))
	defer receiver.Close()
	target:=receiver.URL+"/notifications"
	client,e:=notificationClient(target)
	if e!=nil { t.Fatal(e) }
	if result:=sendNotification(context.Background(),client,target,item);!result.accepted { t.Fatal(result) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	for _,path:=range []string{"/lab/security-sla","/lab/security-sla-report"} {
		resp,e:=c.Get(server.URL+path)
		if e!=nil { t.Fatal(e) }
		resp.Body.Close()
		if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
		req,e:=http.NewRequest("GET",server.URL+path,nil)
		if e!=nil { t.Fatal(e) }
		req.SetBasicAuth("lab-admin",string(pw))
		resp,e=c.Do(req)
		if e!=nil { t.Fatal(e) }
		if resp.StatusCode!=200 || resp.Header.Get("Cache-Control")!="no-store" { resp.Body.Close();t.Fatal(resp.StatusCode) }
		if strings.HasSuffix(path,"-report") {
			if !strings.Contains(resp.Header.Get("Content-Type"),"text/html") { t.Fatal(resp.Header) }
		} else {
			var r SecuritySLAReport
			if json.NewDecoder(resp.Body).Decode(&r)!=nil || r.Open!=1 || r.Overdue!=1 || r.Unqueued!=0 { t.Fatal(r) }
		}
		resp.Body.Close()
	}
}
