package main

import (
 "html/template"
 "net/http"
 "time"
 "eop.local/s1lab/internal/channelhealth"
)
type DeliveryChannelReport struct{
 channelhealth.Report
 AsOf time.Time `json:"as_of"`
 Pending int `json:"pending_notifications"`
 QueueStatus string `json:"queue_status"`
 Limitation string `json:"limitation"`
}
func makeDeliveryChannelReport(s State,now time.Time)DeliveryChannelReport{
 r:=DeliveryChannelReport{Report:channelhealth.Review(s.DeliveryChannel,now),AsOf:now,QueueStatus:"retained_queue",Limitation:"Last observed configured loopback receiver scope only; not worker liveness or active availability monitoring. Changing the explicitly configured receiver resets counters on its first committed attempt. Three consecutive transient failures (transport, HTTP 408/429/5xx) open a 60-second cooldown; eligible real queue delivery probes after expiry. Nonretry HTTP rejection ends transient streak but is not acceptance. Local errors do not establish receiver failure; local error during a probe renews cooldown. No dummy probes, no retries consumed during cooldown. Observations older than five minutes are stale. Attempt and channel state commit together after response; crash before commit may replay. Receiver acceptance is not human acknowledgment. No external channel or exactly-once guarantee."}
 if len(s.Notifications)>notificationLimit{r.QueueStatus="scan_limit_exceeded";return r}
 for _,n:=range s.Notifications{if n.Status=="pending"{r.Pending++}}
 return r
}
func(a *app)readDeliveryChannelHealth(w http.ResponseWriter,r *http.Request)(DeliveryChannelReport,bool){
 if !a.admin(w,r){return DeliveryChannelReport{},false}
 a.s.mu.Lock();defer a.s.mu.Unlock()
 return makeDeliveryChannelReport(a.s.s,time.Now().UTC()),true
}
func(a *app)getDeliveryChannelHealth(w http.ResponseWriter,r *http.Request){if v,ok:=a.readDeliveryChannelHealth(w,r);ok{jsonOut(w,200,v)}}
var deliveryChannelTemplate=template.Must(template.New("delivery-channel").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Delivery channel health</title><style>body{font:16px system-ui;background:#f4f6fa;color:#172337;margin:0}main{max-width:1000px;margin:auto;padding:24px}section{background:white;padding:18px;margin:16px 0;border:1px solid #dae1e9;border-radius:8px}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:.6rem;border-bottom:1px solid #ddd}p{line-height:1.5}</style><main><nav><a href="/lab/alert-center-report">Alert Center</a> · <a href="/lab/delivery-archive-report">Archive</a> · <a href="/lab/delivery-channel-health">JSON</a></nav><h1>Delivery channel health</h1><p>{{.AsOf}} · {{.Status}} · Circuit {{.Circuit}}</p><p>{{.Limitation}}</p><section><h2>Observed receiver outcomes</h2>{{if ne .Status "invalid_evidence"}}<table><tr><th>Committed attempts</th><td>{{.Health.Attempts}}</td></tr><tr><th>Accepted</th><td>{{.Health.Accepted}}</td></tr><tr><th>Transient failures</th><td>{{.Health.Transient}}</td></tr><tr><th>Receiver rejections</th><td>{{.Health.Rejected}}</td></tr><tr><th>Local failures</th><td>{{.Health.Local}}</td></tr><tr><th>Transient streak (capped)</th><td>{{.Health.Streak}}</td></tr><tr><th>Last attempt start</th><td>{{if not .Health.LastAt.IsZero}}{{.Health.LastAt}}{{else}}none{{end}}</td></tr><tr><th>Last accepted attempt start</th><td>{{if not .Health.LastAccepted.IsZero}}{{.Health.LastAccepted}}{{else}}none{{end}}</td></tr><tr><th>Cooldown until</th><td>{{if not .Health.OpenUntil.IsZero}}{{.Health.OpenUntil}}{{else}}not open{{end}}</td></tr></table>{{else}}<p>Health evidence invalid; counters unavailable.</p>{{end}}</section><section><h2>Pending queue</h2>{{if eq .QueueStatus "retained_queue"}}<p>{{.Pending}} pending notifications; individual retry timing and incident ordering also apply.</p>{{else}}<p>Queue scan limit exceeded.</p>{{end}}</section></main></html>`))
func(a *app)deliveryChannelHealthPage(w http.ResponseWriter,r *http.Request){if v,ok:=a.readDeliveryChannelHealth(w,r);ok{w.Header().Set("Content-Type","text/html; charset=utf-8");_ = deliveryChannelTemplate.Execute(w,v)}}
