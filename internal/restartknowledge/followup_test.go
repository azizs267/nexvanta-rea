package restartknowledge

import (
 "testing"
 "time"
)

func TestReviewFollowups(t *testing.T){
 n:=time.Date(2026,12,13,10,0,0,0,time.UTC)
 a:="00000000-0000-0000-0000-000000000001";b:="00000000-0000-0000-0000-000000000002";c:="00000000-0000-0000-0000-000000000003";d:="00000000-0000-0000-0000-000000000004";e:="00000000-0000-0000-0000-000000000005";f:="00000000-0000-0000-0000-000000000006"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n.Add(-time.Hour),Revision:8,Reviews:[]WorkspaceReview{{2,n.Add(-30*time.Minute),a,"follow_up_requested"},{3,n.Add(-20*time.Minute),a,"follow_up_requested"},{4,n.Add(-10*time.Minute),b,"follow_up_requested"},{5,n.Add(-10*time.Minute),c,"follow_up_requested"},{6,n.Add(-10*time.Minute),d,"follow_up_requested"},{7,n.Add(-10*time.Minute),e,"follow_up_requested"},{8,n.Add(-10*time.Minute),f,"follow_up_requested"}}}
 tasks:=[]FollowupTask{{Device:a,Status:"task_available",TaskID:a,Stage:"investigating",Revision:2,LastActivity:n.Add(-15*time.Minute),Reassessment:"not_awaiting"},{Device:b,Status:"task_available",TaskID:b,Stage:"awaiting_reassessment",Revision:3,LastActivity:n.Add(-10*time.Minute),Reassessment:"no_current_signal_unverified"},{Device:c,Status:"task_not_retained"},{Device:d,Status:"device_unavailable"},{Device:e,Status:"task_available",TaskID:e,Stage:"proposed",LastActivity:n.Add(-20*time.Minute),Reassessment:"not_awaiting"},{Device:f,Status:"task_available",TaskID:f,Stage:"assigned",Revision:1,LastActivity:n,Reassessment:"not_awaiting"}}
 r:=ReviewFollowups(w,tasks,n)
 if r.Status!="review_available"||r.Total!=6||r.Pending!=2||r.Assigned!=1||r.Investigating!=1||r.Awaiting!=1||r.Unavailable!=1||r.LaterActivity!=2||r.Rows[0].Requests!=2||r.Rows[0].RequestRevision!=3||!r.Rows[0].ActivityAfterRequest||r.Rows[1].ActivityAfterRequest||r.Rows[1].Reassessment!="no_current_signal_unverified"{t.Fatal(r)}
 for _,tc:=range []struct{name string;change func([]FollowupTask)[]FollowupTask}{
  {"missing",func(v []FollowupTask)[]FollowupTask{return v[:5]}},
  {"duplicate",func(v []FollowupTask)[]FollowupTask{return append(v,v[0])}},
  {"foreign",func(v []FollowupTask)[]FollowupTask{v[0].Device="other";return v}},
  {"future",func(v []FollowupTask)[]FollowupTask{v[0].LastActivity=n.Add(time.Second);return v}},
  {"invalid stage",func(v []FollowupTask)[]FollowupTask{v[0].Stage="closed";return v}},
  {"invalid outcome",func(v []FollowupTask)[]FollowupTask{v[1].Reassessment="verified_fix";return v}},
  {"invalid task id",func(v []FollowupTask)[]FollowupTask{v[0].TaskID="bad";return v}},
  {"unavailable payload",func(v []FollowupTask)[]FollowupTask{v[2].TaskID=a;return v}},
  {"invalid revision",func(v []FollowupTask)[]FollowupTask{v[0].Revision=33;return v}},
 }{t.Run(tc.name,func(t *testing.T){v:=ReviewFollowups(w,tc.change(append([]FollowupTask{},tasks...)),n);if v.Status!="invalid_input"||v.Total!=0||len(v.Rows)!=0{t.Fatal(v)}})}
 w.Revision=2;w.Reviews=[]WorkspaceReview{{2,n,a,"evidence_reviewed"}}
 if v:=ReviewFollowups(w,nil,n);v.Status!="no_followup_requests"||v.Total!=0{t.Fatal(v)}
 w.Revision=3
 if v:=ReviewFollowups(w,nil,n);v.Status!="invalid_input"{t.Fatal(v)}
}
