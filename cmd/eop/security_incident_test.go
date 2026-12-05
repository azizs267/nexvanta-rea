package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSecurityIncidentOpeningEscalationAndStale(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.4")
	s.Devices[d.ID]=d
	if e:=evaluateSecurityIncidents(&s,n);e!=nil || len(s.SecurityIncidents)!=0 { t.Fatal(e,s.SecurityIncidents) }
	s,code:=applyAdvisoryRisk(s,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	if e:=evaluateSecurityIncidents(&s,n);e!=nil || len(s.SecurityIncidents)!=1 || len(s.Notifications)!=1 { t.Fatal(e,s.SecurityIncidents) }
	id:=s.SecurityIncidents[0].ID
	in:=riskFixture(sourceFixture)
	in.ExpectedRevision=1
	in.Records[0].ScoreTenths=90
	s,code=applyAdvisoryRisk(s,in,n.Add(time.Second))
	if code!=200 { t.Fatal(code) }
	d2:=exposureDevice(n,"synthetic","1.2.4")
	s.Devices[d2.ID]=d2
	for i:=1;i<=2;i++ { if e:=evaluateSecurityIncidents(&s,n.Add(time.Duration(i)*time.Second));e!=nil { t.Fatal(e) } }
	v:=s.SecurityIncidents[0]
	if len(s.SecurityIncidents)!=1 || len(s.Notifications)!=2 || v.ID!=id || v.Severity!="high" || v.Opening.Priority.MatchingDevices!=1 || v.PeakMatched!=2 || s.Notifications[1].Kind!="severity_increased" { t.Fatal(v,s.Notifications) }
	r:=makeSecurityIncidentReport(s,n.Add(25*time.Hour))
	if len(r.Incidents)!=1 || r.Incidents[0].Status!="open" || r.Incidents[0].EvidenceState!="assessment_unavailable" || r.Incidents[0].Current!=nil { t.Fatal(r) }
}
func TestSecurityIncidentAtomicAndCap(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.3")
	s.Devices[d.ID]=d
	s,code:=applyAdvisoryRisk(s,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	s.Notifications=make([]Notification,notificationLimit-1)
	for i:=range s.Notifications { s.Notifications[i]=Notification{ID:uuid(),Status:"pending"} }
	if e:=evaluateSecurityIncidents(&s,n);e==nil || len(s.SecurityIncidents)!=0 || s.SecurityEvaluation!=nil || len(s.Notifications)!=notificationLimit-1 { t.Fatal(e,s.SecurityEvaluation) }
	s.Notifications=nil
	for i:=0;i<securityIncidentLimit;i++ { s.SecurityIncidents=append(s.SecurityIncidents,SecurityIncident{ID:uuid(),Source:sourceFixture,CVE:uuid(),Status:"open"}) }
	if e:=evaluateSecurityIncidents(&s,n);e!=nil || len(s.SecurityIncidents)!=securityIncidentLimit || s.SecurityEvaluation.SuppressedNewGroups!=2 || len(s.Notifications)!=0 { t.Fatal(e,s.SecurityEvaluation) }
}
func TestSecurityIncidentSourceIsolation(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	a:=exposureFixture(t,n,advisoryCurated)
	s.AdvisoryCatalogs[advisoryCurated]=a.AdvisoryCatalogs[advisoryCurated]
	s.AdvisoryMappings[advisoryCurated]=a.AdvisoryMappings[advisoryCurated]
	for _,src:=range []string{sourceFixture,advisoryCurated} {
		var code int
		s,code=applyAdvisoryRisk(s,riskFixture(src),n)
		if code!=200 { t.Fatal(code) }
	}
	for _,d:=range []Device{exposureDevice(n,"synthetic","1.2.4"),exposureDevice(n,"native","1.2.4")} { s.Devices[d.ID]=d }
	if e:=evaluateSecurityIncidents(&s,n);e!=nil || len(s.SecurityIncidents)!=2 || s.SecurityIncidents[0].Source==s.SecurityIncidents[1].Source { t.Fatal(e,s.SecurityIncidents) }
}
func TestSecurityIncidentSoftwareIngestionAndAdmin(t *testing.T) {
	dir,a,server,c,tok:=lab(t)
	out,dc,_:=device(t,dir,server,c,tok)
	n:=time.Now().UTC()
	seed:=exposureFixture(t,n,sourceFixture)
	seed,code:=applyAdvisoryRisk(seed,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	a.s.mu.Lock()
	next:=clone(a.s.s)
	next.AdvisoryCatalogs=seed.AdvisoryCatalogs
	next.AdvisoryMappings=seed.AdvisoryMappings
	next.AdvisoryRisk=seed.AdvisoryRisk
	e:=a.s.save(next)
	a.s.mu.Unlock()
	if e!=nil { t.Fatal(e) }
	// Cohort fixtures intentionally predate the observation window; live
	// ingestion requires a fresh collection timestamp and enrolled identity.
	in:=SoftwareSnapshot{DeviceID:out.DeviceID,Source:sourceFixture,CollectedAt:time.Now().UTC(),Complete:true,Software:[]SoftwareTuple{{"Demo ERP","Demo Systems","1.2.4"}}}
	if e:=validateSoftware(in,time.Now().UTC());e!=nil { t.Fatal(e) }
	status(t,dc,server.URL+"/lab/agent/software","",j(t,in),200)
	s,e:=loadStore(dir)
	if e!=nil || len(s.s.SecurityIncidents)!=1 || len(s.s.Notifications)!=1 { t.Fatal(e) }
	u:=server.URL+"/lab/security-incidents"
	resp,e:=c.Get(u)
	if e!=nil { t.Fatal(e) }
	resp.Body.Close()
	if resp.StatusCode!=401 { t.Fatal(resp.StatusCode) }
	pw,e:=read(dir,"admin-password")
	if e!=nil { t.Fatal(e) }
	req,_:=http.NewRequest("GET",u,nil)
	req.SetBasicAuth("lab-admin",string(pw))
	resp,e=c.Do(req)
	if e!=nil { t.Fatal(e) }
	defer resp.Body.Close()
	var r SecurityIncidentReport
	if resp.StatusCode!=200 || json.NewDecoder(resp.Body).Decode(&r)!=nil || len(r.Incidents)!=1 || r.Incidents[0].Current==nil || resp.Header.Get("Cache-Control")!="no-store" { t.Fatal(resp.StatusCode,r) }
}
func TestSecurityIncidentNotificationPrivacy(t *testing.T) {
	n:=time.Now().UTC()
	s:=exposureFixture(t,n,sourceFixture)
	d:=exposureDevice(n,"synthetic","1.2.4")
	s.Devices[d.ID]=d
	s,code:=applyAdvisoryRisk(s,riskFixture(sourceFixture),n)
	if code!=200 { t.Fatal(code) }
	if e:=evaluateSecurityIncidents(&s,n);e!=nil { t.Fatal(e) }
	item:=s.Notifications[0]
	receiver:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		var b map[string]any
		if json.NewDecoder(r.Body).Decode(&b)!=nil || b["scope"]!="security_review" || b["rule"]!=securityIncidentRule || b["cve_id"]!="CVE-2099-90001" || b["devices_with_potential_match"]!=float64(1) || b["device_id"]!=nil || b["software"]!=nil || b["evidence_url"]!=nil || r.Header.Get("Idempotency-Key")!=item.ID { t.Error(b) }
		w.WriteHeader(204)
	}))
	defer receiver.Close()
	target:=receiver.URL+"/notifications"
	client,e:=notificationClient(target)
	if e!=nil { t.Fatal(e) }
	if r:=sendNotification(context.Background(),client,target,item);!r.accepted { t.Fatal(r) }
}
