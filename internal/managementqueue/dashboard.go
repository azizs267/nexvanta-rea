package managementqueue

import (
 "bytes"
 "context"
 "errors"
 "html/template"
 "net/http"
 "net/url"
 "time"

 "eop.local/s1lab/internal/restartknowledge"
)

const DashboardPath="/v2/management/dashboard"

type dashboardRequest struct {
 view,kind,device,question string
 queueCursor *Cursor
 incidentCursor *IncidentCursor
 issue IncidentCursor
}
func parseDashboard(raw string)(dashboardRequest,error){
 var d dashboardRequest
 if len(raw)>512{return d,errors.New("invalid query")}
 q,e:=url.ParseQuery(raw);if e!=nil{return d,errors.New("invalid query")}
 d.view=q.Get("view");if d.view==""{d.view="queue"}
 d.kind=q.Get("kind");if d.kind==""{d.kind="reliability"}
 if queueSQL(d.kind)==""{return d,errors.New("invalid kind")}
 allowed:=map[string]bool{"view":true,"kind":true}
 switch d.view{
 case "queue":
  allowed["after_device"]=true;allowed["after_source"]=true
  if q.Has("after_device")||q.Has("after_source"){c:=Cursor{q.Get("after_device"),q.Get("after_source")};if !validCursor(c){return d,errors.New("invalid cursor")};d.queueCursor=&c}
 case "incidents":
  allowed["device"]=true;allowed["after_source"]=true;allowed["after_issue"]=true
  d.device=q.Get("device");if !devicePattern.MatchString(d.device){return d,errors.New("invalid device")}
  if q.Has("after_source")||q.Has("after_issue"){c:=IncidentCursor{q.Get("after_source"),q.Get("after_issue")};if d.kind!="security"||!validIncidentKey(d.kind,c){return d,errors.New("invalid cursor")};d.incidentCursor=&c}
 case "cross-signal":
  allowed["device"]=true;allowed["source"]=true
  d.device=q.Get("device");d.issue.Source=q.Get("source")
  if d.kind!="reliability"||!devicePattern.MatchString(d.device)||!validIncidentKey("reliability",IncidentCursor{d.issue.Source,"EW-RESTART"}){return d,errors.New("invalid cross-signal scope")}
 case "history","restart-review","restart-assistant","reliability-assistant":
  allowed["device"]=true;allowed["source"]=true;allowed["issue"]=true
  d.device=q.Get("device");d.issue=IncidentCursor{q.Get("source"),q.Get("issue")}
  if !devicePattern.MatchString(d.device)||!validIncidentKey(d.kind,d.issue){return d,errors.New("invalid issue")}
  if (d.view=="restart-review"||d.view=="restart-assistant")&&(d.kind!="reliability"||d.issue.Issue!="EW-RESTART"){return d,errors.New("invalid restart scope")}
  if d.view=="restart-assistant"{allowed["question"]=true;d.question=q.Get("question");if !restartknowledge.ValidTenantQuestion(d.question){return d,errors.New("unsupported question")}}
  if d.view=="reliability-assistant"{allowed["question"]=true;d.question=q.Get("question");if d.kind!="reliability"||!restartknowledge.ValidReliabilityQuestion(d.issue.Issue,d.question){return d,errors.New("unsupported reliability question")}}
 default:return d,errors.New("invalid view")
 }
 for k,v:=range q{if !allowed[k]||len(v)!=1||v[0]==""{return d,errors.New("invalid query")}}
 return d,nil
}

func dashboardLink(view,kind,device,source,issue string)string{
 q:=url.Values{"view":{view},"kind":{kind}}
 if device!=""{q.Set("device",device)}
 if view=="history"||view=="restart-review"||view=="restart-assistant"||view=="reliability-assistant"{q.Set("source",source);q.Set("issue",issue)}
 return DashboardPath+"?"+q.Encode()
}
func nextQueueLink(kind string,c *Cursor)string{
 if c==nil{return ""}
 return DashboardPath+"?"+url.Values{"view":{"queue"},"kind":{kind},"after_device":{c.Device},"after_source":{c.Source}}.Encode()
}
func nextIncidentLink(kind,device string,c *IncidentCursor)string{
 if c==nil{return ""}
 return DashboardPath+"?"+url.Values{"view":{"incidents"},"kind":{kind},"device":{device},"after_source":{c.Source},"after_issue":{c.Issue}}.Encode()
}
type dashboardData struct{
 View,Kind,Device string
 Queue *Page
 Incidents *IncidentPage
 History *History
 RestartReview *RestartReview
 Assistant *restartknowledge.TenantAnswer
 AssistantSource string
 ReliabilityAssistant *restartknowledge.ReliabilityAnswer
 AssistantIssue string
 CrossSignals *CrossSignalReview
 Next string
}
var dashboardTemplate=template.Must(template.New("dashboard").Funcs(template.FuncMap{"link":dashboardLink,"assistantLink":tenantAssistantLink,"reliabilityLink":reliabilityAssistantLink,"crossSignalLink":crossSignalLink}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Nexvanta | Operations Center</title>
<style>
*{box-sizing:border-box}body{margin:0;background:#f2f5f8;color:#17263a;font:15px system-ui,sans-serif}header{background:#14283f;color:white;padding:22px 5%}header small{color:#cbd7e4}main{max-width:1200px;margin:auto;padding:24px}nav{display:flex;gap:12px;flex-wrap:wrap;margin:0 0 22px}a{color:#1858a1;text-underline-offset:3px}nav a,.next{display:inline-block;padding:10px 14px;background:white;border:1px solid #cbd5e1;border-radius:7px}section{background:white;border:1px solid #dce3eb;border-radius:10px;padding:20px;margin-bottom:16px}h1{font-size:24px;margin:0 0 4px}h2{font-size:20px;margin-top:0}p{line-height:1.6}.muted{color:#526277}.table{overflow-x:auto}table{border-collapse:collapse;width:100%;font-size:14px}th,td{text-align:left;padding:12px 10px;border-bottom:1px solid #e5eaf0;vertical-align:top}th{background:#f5f7fa;color:#34445a}td{overflow-wrap:anywhere}.tag{display:inline-block;border:1px solid #cbd5e1;border-radius:5px;padding:3px 6px}.warning{border-left:4px solid #b7791f;background:#fff9ee;padding:10px 14px}.next{margin-top:16px}code{font-size:12px}footer{color:#526277;padding:12px 0}a:focus-visible{outline:3px solid #1858a1;outline-offset:3px}@media(max-width:600px){main{padding:12px}section{padding:14px}}
</style></head><body><header><h1>NEXVANTA | Operations Center</h1><small>Tenant-scoped read-only management • Lab candidate</small></header>
<main><nav aria-label="Management views"><a href="{{link "queue" "reliability" "" "" ""}}">Reliability queue</a><a href="{{link "queue" "security" "" "" ""}}">Security queue</a>{{if .Device}}<a href="{{link "incidents" .Kind .Device "" ""}}">Endpoint incidents</a>{{end}}</nav>
{{if .Queue}}<section><h2>{{.Kind}} review queue</h2><p class="muted">Showing {{len .Queue.Rows}} review scopes on this page, not total endpoints.</p><div class="table"><table><thead><tr><th>Endpoint ID</th><th>Source</th><th>Review state</th><th>Generation</th><th>Evaluated at (UTC)</th></tr></thead><tbody>{{range .Queue.Rows}}<tr><td><a href="{{link "incidents" $.Kind .Device "" ""}}"><code>{{.Device}}</code></a></td><td>{{.Source}}</td><td><span class="tag">{{.State}}</span></td><td>{{.Generation}}</td><td>{{if .EvaluatedAt}}{{.EvaluatedAt}}{{else}}Unavailable{{end}}</td></tr>{{else}}<tr><td colspan="5">No review scopes returned on this page. This is not proof of fleet health.</td></tr>{{end}}</tbody></table></div><p class="warning">{{.Queue.Limitation}}</p>{{if .Next}}<a class="next" href="{{.Next}}">Next page</a>{{end}}</section>{{end}}
{{if .Incidents}}<section><h2>Endpoint incidents • {{.Kind}}</h2>{{if eq .Kind "reliability"}}<p>Cross-signal investigation: <a href="{{crossSignalLink .Device "native"}}">Native evidence</a> · <a href="{{crossSignalLink .Device "synthetic"}}">Synthetic evidence</a></p>{{end}}<p><code>{{.Device}}</code> — {{if .Incidents.Enabled}}Enabled{{else}}Disabled: historical context only{{end}}</p><div class="table"><table><thead><tr><th>Issue</th><th>Source</th><th>Stage / revision</th><th>Assignment active</th><th>Review state</th><th>Observation</th><th>Reassessment</th></tr></thead><tbody>{{range .Incidents.Rows}}<tr><td><a href="{{link "history" $.Kind $.Device .Source .Issue}}">{{.Issue}}</a>{{if and (eq $.Kind "reliability") (eq .Issue "EW-RESTART")}}<p><a href="{{link "restart-review" $.Kind $.Device .Source .Issue}}">Investigate restart</a></p>{{else if eq $.Kind "reliability"}}<p><a href="{{reliabilityLink $.Device .Source .Issue "current"}}">Ask Diagnostic Assistant</a></p>{{end}}</td><td>{{.Source}}</td><td>{{.Stage}} / {{.Revision}}</td><td>{{if .AssignmentActive}}Yes{{else}}No{{end}}</td><td>{{.State}}</td><td>{{.Observation}}</td><td>{{.Reassessment}}</td></tr>{{else}}<tr><td colspan="7">No retained incidents returned. This does not establish health.</td></tr>{{end}}</tbody></table></div><p class="warning">{{.Incidents.Limitation}}</p>{{if .Next}}<a class="next" href="{{.Next}}">Next page</a>{{end}}</section>{{end}}
{{if .History}}<section><h2>Maintenance history • {{.History.Issue}}</h2>{{if and (eq .Kind "reliability") (eq .History.Issue "EW-RESTART")}}<p><a href="{{link "restart-review" .Kind .Device .History.Source .History.Issue}}">Open combined restart investigation</a></p>{{end}}<p><code>{{.Device}}</code> • {{.History.Source}} • {{if .History.Enabled}}Enabled{{else}}Disabled{{end}}</p><div class="table"><table><thead><tr><th>Action revision</th><th>Action at (UTC)</th><th>Outcome</th><th>Observed at (UTC)</th><th>Baseline catalog</th></tr></thead><tbody>{{range .History.Rows}}<tr><td>{{.Revision}}</td><td>{{.ActionAt}}</td><td>{{.Outcome}}</td><td>{{if .ObservedAt}}{{.ObservedAt}}{{else}}Not recorded{{end}}</td><td>{{if .CatalogRevision}}{{.CatalogRevision}}{{else}}Not applicable{{end}}</td></tr>{{else}}<tr><td colspan="5">No recorded maintenance observations returned.</td></tr>{{end}}</tbody></table></div>{{with .History.RestartSummary}}<h3>Restart maintenance outcome summary</h3><p>Audited actions: {{.Actions}} · Persistent signal: {{.Persistent}} · No signal (unverified): {{.NoSignal}} · Both outcomes: {{.Both}} · Later persistent observation: {{.LaterPersistent}} · No eligible observation: {{.Pending}} · Legacy baseline unavailable: {{.Legacy}}</p><p class="warning">{{.Limitation}}</p>{{end}}{{with .History.RestartGuidance}}<h3>Historical troubleshooting checks</h3><p>{{.Status}} · Total {{.Total}}{{if .Truncated}} · Additional checks omitted{{end}}</p><ul>{{range .Checks}}<li>Action revision {{.Revision}} · {{.Check}}</li>{{else}}<li>No additional historical check available.</li>{{end}}</ul><p class="warning">{{.Limitation}}</p>{{end}}<p class="warning">{{.History.Limitation}}</p></section>{{end}}
{{with .RestartReview}}{{template "restart-review" .}}<p><a href="{{assistantLink .Device .Source "why-restart"}}">Ask Diagnostic Assistant</a></p><p><a href="{{link "history" "reliability" .Device .Source "EW-RESTART"}}">Open full maintenance history</a></p>{{end}}
{{if .Assistant}}<section aria-labelledby="assistant-title"><h2 id="assistant-title">Diagnostic Assistant</h2><p><code>{{.Device}}</code> · Source: {{.AssistantSource}}</p><nav aria-label="Supported diagnostic questions"><a href="{{assistantLink .Device .AssistantSource "why-restart"}}">Why does this endpoint restart?</a><a href="{{assistantLink .Device .AssistantSource "maintenance-history"}}">What maintenance evidence is retained?</a><a href="{{assistantLink .Device .AssistantSource "next-checks"}}">What should I check next?</a></nav><h3>Answer</h3><p>{{.Assistant.Answer}}</p><p class="muted">Evidence status: {{.Assistant.Status}}</p><h3>Investigation checks</h3><ol>{{range .Assistant.Checks}}<li>{{.}}</li>{{else}}<li>No additional check available.</li>{{end}}</ol><p class="warning">Fixed rule-based guidance, not a confirmed diagnosis or a generative AI response. No automatic remediation.</p><p><a href="{{link "restart-review" "reliability" .Device .AssistantSource "EW-RESTART"}}">Open evidence and maintenance history</a></p></section>{{end}}
{{if .ReliabilityAssistant}}<section aria-labelledby="reliability-assistant-title"><h2 id="reliability-assistant-title">Diagnostic Assistant · {{.ReliabilityAssistant.Label}}</h2><p><code>{{.Device}}</code> · {{.AssistantSource}} · {{.AssistantIssue}}</p><nav aria-label="Supported reliability questions"><a href="{{reliabilityLink .Device .AssistantSource .AssistantIssue "current"}}">What is the current warning?</a><a href="{{reliabilityLink .Device .AssistantSource .AssistantIssue "maintenance-history"}}">What maintenance evidence is retained?</a><a href="{{reliabilityLink .Device .AssistantSource .AssistantIssue "next-checks"}}">What should I check next?</a></nav><h3>Answer</h3><p>{{.ReliabilityAssistant.Answer}}</p><p>Evidence status: {{.ReliabilityAssistant.Status}}</p><h3>Investigation checks</h3><ol>{{range .ReliabilityAssistant.Checks}}<li>{{.}}</li>{{else}}<li>No additional check available.</li>{{end}}</ol><p class="warning">Rule-based observations, not verified root cause or repair. No automatic remediation.</p><p><a href="{{link "history" "reliability" .Device .AssistantSource .AssistantIssue}}">Open maintenance history</a></p></section>{{end}}
{{with .CrossSignals}}<section aria-labelledby="cross-signal-title"><h2 id="cross-signal-title">Cross-signal investigation</h2><p><code>{{.Device}}</code> · Source: {{.Source}}</p><p>Status: {{.Overview.Status}}</p>{{if ne .Overview.Status "disabled"}}<p>Present warnings: {{.Overview.Present}} · No signal (unverified): {{.Overview.Quiet}} · Unavailable or not retained: {{.Overview.Unavailable}}</p><table><thead><tr><th>Rule</th><th>Observation</th><th>Investigation</th></tr></thead><tbody>{{range .Overview.Rows}}<tr><td>{{.Issue}}</td><td>{{.State}}</td><td>{{if eq .Issue "EW-RESTART"}}<a href="{{assistantLink $.CrossSignals.Device $.CrossSignals.Source "why-restart"}}">Open assistant</a>{{else}}<a href="{{reliabilityLink $.CrossSignals.Device $.CrossSignals.Source .Issue "current"}}">Open assistant</a>{{end}}</td></tr>{{end}}</tbody></table><h3>Combined investigation checks</h3><ol>{{range .Overview.Checks}}<li>{{.}}</li>{{else}}<li>No additional combined check supported.</li>{{end}}</ol>{{else}}<p>Current assessment suppressed for disabled endpoint.</p>{{end}}<p class="warning">{{.Overview.Limitation}}</p></section>{{end}}
<footer>Evaluation state is not confirmed health. Root cause and repair must be independently verified. No remote commands or automatic remediation.</footer></main></body></html>`+restartReviewHTML))

// NewDashboardHandler requires the trusted session integration boundary. It
// does not register a listener or implement authentication.
func NewDashboardHandler(resolve SessionResolver)(http.Handler,error){
 if resolve==nil{return nil,errors.New("authenticated session resolver required")}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Referrer-Policy","no-referrer")
  w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
  w.Header().Set("X-Frame-Options","DENY")
  fail:=func(status int){http.Error(w,"Management view unavailable",status)}
  if r.URL.Path!=DashboardPath||r.URL.RawPath!=""{fail(404);return}
  if r.Method!="GET"{w.Header().Set("Allow","GET");fail(405);return}
  if r.ContentLength!=0||len(r.TransferEncoding)!=0{fail(400);return}
  d,e:=parseDashboard(r.URL.RawQuery);if e!=nil{fail(400);return}
  ctx,cancel:=context.WithTimeout(r.Context(),5*time.Second);defer cancel()
  db,release,e:=resolve(ctx,r.WithContext(ctx));if release!=nil{defer release()}
  if e!=nil{fail(401);return};if db==nil||release==nil{fail(503);return}
  model:=dashboardData{View:d.view,Kind:d.kind,Device:d.device}
  switch d.view{
  case "queue":p,err:=Read(ctx,db,d.kind,d.queueCursor);if err!=nil{fail(503);return};model.Queue=&p;model.Next=nextQueueLink(d.kind,p.Next)
  case "incidents":p,err:=ReadIncidents(ctx,db,d.device,d.kind,d.incidentCursor);if err!=nil{fail(503);return};model.Incidents=&p;model.Next=nextIncidentLink(d.kind,d.device,p.Next)
  case "history":p,err:=ReadHistory(ctx,db,d.device,d.kind,d.issue);if err!=nil{fail(503);return};model.History=&p
  case "restart-review":p,err:=ReadRestartReview(ctx,db,d.device,d.issue.Source);if err!=nil{fail(503);return};model.RestartReview=&p
  case "restart-assistant":p,err:=ReadRestartReview(ctx,db,d.device,d.issue.Source);if err!=nil{fail(503);return};answer:=makeTenantRestartAnswer(p,d.question);model.Assistant=&answer;model.AssistantSource=p.Source
  case "cross-signal":p,err:=ReadCrossSignalReview(ctx,db,d.device,d.issue.Source);if err!=nil{fail(503);return};model.CrossSignals=&p
  case "reliability-assistant":answer,err:=ReadReliabilityAnswer(ctx,db,d.device,d.issue,d.question);if err!=nil{fail(503);return};model.ReliabilityAssistant=&answer;model.AssistantSource=d.issue.Source;model.AssistantIssue=d.issue.Issue
  }
  var buf bytes.Buffer
  if e=dashboardTemplate.Execute(&buf,model);e!=nil||buf.Len()>256*1024{fail(503);return}
  w.Header().Set("Content-Type","text/html; charset=utf-8")
  w.WriteHeader(200);_,_=w.Write(buf.Bytes())
 }),nil
}
