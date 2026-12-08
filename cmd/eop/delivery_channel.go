package main

import (
 "html/template"
 "net/http"
 "strings"
 "time"
 "eop.local/s1lab/internal/channelhealth"
)

func deliveryChannelOutcome(r notificationResult)string{
 if r.accepted{return "accepted"}
 if r.retry{return "retryable_failure"}
 if strings.HasPrefix(r.label,"http_"){return "receiver_rejected"}
 return "local_error"
}
type DeliveryChannelReport struct{
 AsOf time.Time `json:"as_of"`
 Status string `json:"status"`
 LastAt time.Time `json:"last_observation_at"`
 LastOutcome string `json:"last_outcome"`
 OpenUntil time.Time `json:"open_until"`
 Consecutive int `json:"consecutive_retryable_failures"`
 Accepted uint64 `json:"committed_accepted"`
 Retryable uint64 `json:"committed_retryable_failures"`
 Rejected uint64 `json:"committed_receiver_rejections"`
 Local uint64 `json:"committed_local_errors"`
 Threshold int `json:"failure_threshold"`
 CooldownSeconds int64 `json:"cooldown_seconds"`
 Limitation string `json:"limitation"`
}
func makeDeliveryChannel(s channelhealth.State,now time.Time)DeliveryChannelReport{
 r:=DeliveryChannelReport{AsOf:now,Status:s.Status(now),Threshold:channelhealth.Threshold,CooldownSeconds:int64(channelhealth.Cooldown/time.Second),Limitation:"Last committed receiver observation for one configured loopback target. Not a live availability probe, uptime percentage or worker heartbeat. Target change starts a new observation epoch on next committed result. Three consecutive retryable failures open the circuit for 30 seconds from attempt start; an eligible queued notification acts as recovery probe. No attempts consumed during hold. A nonretryable HTTP response establishes a response, not successful delivery. No synthetic probes, external channels, exactly-once guarantee or human acknowledgment."}
 if r.Status=="invalid_state"||r.Status=="no_observations"{return r}
 r.LastAt=s.LastAt;r.LastOutcome=s.LastOutcome;r.OpenUntil=s.OpenUntil;r.Consecutive=s.Consecutive;r.Accepted=s.Accepted;r.Retryable=s.Retryable;r.Rejected=s.Rejected;r.Local=s.Local
 return r
}
func(a *app)readDeliveryChannel(w http.ResponseWriter,r *http.Request)(DeliveryChannelReport,bool){
 if !a.admin(w,r){return DeliveryChannelReport{},false}
 a.s.mu.Lock();s:=a.s.s.DeliveryChannel;now:=time.Now().UTC();a.s.mu.Unlock()
 return makeDeliveryChannel(s,now),true
}
func(a *app)getDeliveryChannel(w http.ResponseWriter,r *http.Request){if v,ok:=a.readDeliveryChannel(w,r);ok{jsonOut(w,200,v)}}
var deliveryChannelTemplate=template.Must(template.New("delivery-channel").Parse(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Delivery channel health</title><style>body{font:16px system-ui;max-width:900px;margin:2rem auto;padding:1rem;color:#172337}table{border-collapse:collapse;width:100%}td,th{text-align:left;padding:.6rem;border-bottom:1px solid #ddd}p{line-height:1.5}</style><nav><a href="/lab/alert-center-report">Alert Center</a> · <a href="/lab/delivery-archive-report">Delivery analytics</a> · <a href="/lab/delivery-channel">JSON</a></nav><h1>Delivery channel health</h1><p>{{.AsOf}} · {{.Status}}</p><p>{{.Limitation}}</p><p>Threshold {{.Threshold}} · Cooldown {{.CooldownSeconds}} seconds</p>{{if or (eq .Status "invalid_state") (eq .Status "no_observations")}}<p>No eligible channel observations for review.</p>{{else}}<table><tr><th>Observation</th><th>Value</th></tr><tr><td>Last attempt start</td><td>{{.LastAt}}</td></tr><tr><td>Last outcome</td><td>{{.LastOutcome}}</td></tr><tr><td>Consecutive retryable failures</td><td>{{.Consecutive}}</td></tr>{{if or (eq .Status "circuit_open") (eq .Status "probe_eligible")}}<tr><td>Hold until</td><td>{{.OpenUntil}}</td></tr>{{end}}<tr><td>Committed accepted</td><td>{{.Accepted}}</td></tr><tr><td>Committed retryable failures</td><td>{{.Retryable}}</td></tr><tr><td>Committed receiver rejections</td><td>{{.Rejected}}</td></tr><tr><td>Committed local errors</td><td>{{.Local}}</td></tr></table>{{end}}</html>`))
func(a *app)deliveryChannelPage(w http.ResponseWriter,r *http.Request){if v,ok:=a.readDeliveryChannel(w,r);ok{w.Header().Set("Content-Type","text/html; charset=utf-8");_ = deliveryChannelTemplate.Execute(w,v)}}
