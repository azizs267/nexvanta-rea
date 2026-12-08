package managementqueue

import (
 "bytes"
 "crypto/sha256"
 "crypto/subtle"
 "errors"
 "html/template"
 "net/http"
 "time"
)

const PlatformDashboardPath = "/internal/platform/session-intelligence"
const platformPinLimit = 32

// PlatformSessionOverview captures a coherent, process-local read model.
// It does not poll alert transitions, acknowledge, claim or send notices.
type PlatformSessionOverview struct {
 AsOf time.Time
 Health SessionHealthReport
 History SessionHistoryReport
 Risk SessionRiskReport
 Alerts []SessionAlert
 Queue SessionNoticeStatus
}
func(b *SessionBroker)PlatformSessionOverview()PlatformSessionOverview{
 if b==nil{return PlatformSessionOverview{}}
 a:=&b.audit
 a.mu.Lock()
 now:=b.now().UTC()
 a.advance(now)
 s,h:=a.snapshotLocked(),a.historyLocked(now)
 r:=PlatformSessionOverview{AsOf:now,History:h,Queue:SessionNoticeStatus{Capacity:sessionNoticeLimit}}
 for _,x:=range a.alerts{if x.Code!=""{r.Alerts=append(r.Alerts,x)}}
 for _,n:=range a.notices{
  if n.ID==0{continue}
  switch n.State{case "pending":r.Queue.Pending++;case "in_flight":r.Queue.InFlight++;case "dead":r.Queue.Dead++;case "reconciliation_required":r.Queue.ReconciliationRequired++}
 }
 a.mu.Unlock()
 r.Health=EvaluateSessionHealth(s,now)
 r.Risk=evaluateSessionRisk(s,h,now)
 return r
}

var platformDashboardTemplate=template.Must(template.New("platform").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Nexvanta | Platform session intelligence</title>
<style>body{font:15px system-ui,sans-serif;background:#f2f5f8;color:#17263a;margin:0}header{background:#14283f;color:white;padding:20px}main{max-width:1100px;margin:auto;padding:16px}section{background:white;padding:16px;border:1px solid #dce3eb;border-radius:8px;margin-bottom:16px;overflow:auto}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:8px;border-bottom:1px solid #ddd;vertical-align:top}h2{font-size:20px}p{line-height:1.5}.muted{color:#526277}</style></head>
<body><header><h1>NEXVANTA | Platform session intelligence</h1><p>Privileged process-local lab view • {{.AsOf}}</p></header><main>
<section><h2>Current diagnostic evidence</h2><p>State: {{.Health.State}}</p>{{range .Health.Findings}}<h3>{{.Code}} — {{.Severity}}</h3><p>{{.PossibleCause}}</p><p>{{.RecommendedAction}}</p><p>Evidence: {{.EvidenceConfidence}} {{range .Evidence}}{{.Metric}}={{.Count}}; {{end}}</p>{{else}}<p>No diagnostic findings returned; not proof of health.</p>{{end}}<p class="muted">{{.Health.Limitation}}</p></section>
<section><h2>Early warnings</h2><p>State: {{.Risk.State}}</p>{{range .Risk.Warnings}}<p><strong>{{.Code}} — {{.Stage}} / {{.Severity}}</strong> — {{.RecommendedAction}}</p><p>{{range .Evidence}}{{.Metric}}={{.Count}}; {{end}}</p>{{else}}<p>No warning rules returned.</p>{{end}}<p class="muted">{{.Risk.Limitation}}</p></section>
<section><h2>Completed observation windows</h2><table><thead><tr><th>Start (UTC)</th><th>Evidence</th><th>Admissions</th><th>Pressure</th><th>Provider failures</th><th>Verification failures</th></tr></thead><tbody>{{range .History.Windows}}<tr><td>{{.Start}}</td><td>{{.State}}</td>{{if eq .State "observed"}}<td>{{.Admitted}}</td><td>{{.Pressure}}</td><td>{{.ProviderFailure}}</td><td>{{.VerificationFailure}}</td>{{else}}<td colspan="4">Unavailable</td>{{end}}</tr>{{end}}</tbody></table><p class="muted">{{.History.Limitation}}</p></section>
<section><h2>Retained open alerts</h2><p>Last lifecycle poll state, not a fresh transition scan.</p><table><thead><tr><th>Issue</th><th>Stage</th><th>Revision</th><th>Acknowledgment</th><th>Receiver acceptance</th><th>Reminders queued</th></tr></thead><tbody>{{range .Alerts}}<tr><td>{{.Code}}</td><td>{{.Stage}}</td><td>{{.Revision}}</td><td>{{if .AcknowledgedAt.IsZero}}Not acknowledged{{else}}{{.AcknowledgedAt}}{{end}}</td><td>{{if .LastAcceptedAt.IsZero}}Not recorded for latest notice{{else}}{{.LastAcceptedAt}}{{end}}</td><td>{{.Reminders}}</td></tr>{{else}}<tr><td colspan="6">No retained open alerts; not proof of health.</td></tr>{{end}}</tbody></table></section>
<section><h2>Notification queue</h2><p>Pending {{.Queue.Pending}} • In flight {{.Queue.InFlight}} • Dead letters {{.Queue.Dead}} • Reconciliation required {{.Queue.ReconciliationRequired}} • Capacity {{.Queue.Capacity}}</p><p>In-flight status may include expired leases until the next claim. Receiver acceptance is not administrator acknowledgment.</p></section>
<p>Not tenant data. No persistent audit, cross-replica aggregation, external delivery, confirmed root cause or automated remediation. Production NO-GO.</p></main></body></html>`))

// NewPlatformDashboardHandler requires an independently configured TLS server
// using RequireAndVerifyClientCert and a dedicated platform CA. Exact SHA-256
// leaf certificate pins are an additional explicit platform-operator allowlist.
// No listener, forwarded identity, tenant session cookie or header is trusted.
// Pins are copied at construction; rotation requires replacing the handler.
func NewPlatformDashboardHandler(b *SessionBroker,pins [][32]byte)(http.Handler,error){
 if b==nil||len(pins)==0||len(pins)>platformPinLimit{return nil,errors.New("platform broker and bounded certificate allowlist required")}
 allowed:=append([][32]byte(nil),pins...)
 for _,p:=range allowed{if p==([32]byte{}){return nil,errors.New("invalid certificate pin")}}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Referrer-Policy","no-referrer")
  w.Header().Set("X-Frame-Options","DENY")
  w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
  fail:=func(status int){http.Error(w,"Platform view unavailable",status)}
  if r.URL.Path!=PlatformDashboardPath||r.URL.RawPath!=""{fail(404);return}
  if r.Method!="GET"{w.Header().Set("Allow","GET");fail(405);return}
  if r.URL.RawQuery!=""||r.URL.ForceQuery||r.ContentLength!=0||len(r.TransferEncoding)!=0{fail(400);return}
  if !platformCertificateAllowed(r,allowed,time.Now()){fail(403);return}
  var buf bytes.Buffer
  if e:=platformDashboardTemplate.Execute(&buf,b.PlatformSessionOverview());e!=nil||buf.Len()>128*1024{fail(503);return}
  w.Header().Set("Content-Type","text/html; charset=utf-8")
  w.WriteHeader(200);_,_=w.Write(buf.Bytes())
 }),nil
}
func platformCertificateAllowed(r *http.Request,pins [][32]byte,now time.Time)bool{
 if r.TLS==nil||len(r.TLS.PeerCertificates)==0||len(r.TLS.VerifiedChains)==0{return false}
 leaf:=r.TLS.PeerCertificates[0]
 if leaf==nil||len(leaf.Raw)==0||now.Before(leaf.NotBefore)||!now.Before(leaf.NotAfter){return false}
 verified:=false
 for _,chain:=range r.TLS.VerifiedChains{
  if len(chain)>0&&chain[0]!=nil&&bytes.Equal(chain[0].Raw,leaf.Raw){verified=true;break}
 }
 if !verified{return false}
 sum:=sha256.Sum256(leaf.Raw)
 matched:=0
 for _,p:=range pins{matched|=subtle.ConstantTimeCompare(p[:],sum[:])}
 return matched==1
}
