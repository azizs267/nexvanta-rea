package restartknowledge

import (
 "testing"
 "time"
)

func TestWorkspaceDiagnosticReport(t *testing.T){
 n:=time.Date(2026,12,13,21,0,0,0,time.UTC);id:="00000000-0000-0000-0000-000000000001"
 w:=ClusterWorkspace{Source:"native",Code:159,OpenedAt:n,Revision:2,Reviews:[]WorkspaceReview{{2,n,id,"follow_up_requested"}}}
 f:=ReviewFollowups(w,[]FollowupTask{{Device:id,Status:"task_not_retained"}},n)
 tr:=ReviewCollectionTracking(w,f,n)
 r:=ReviewWorkspaceDiagnosticReport(w,f,tr,n)
 if r.Status!="review_available"||len(r.Endpoints)!=1||r.Endpoints[0].Conclusion.Facts.Pending!=1||len(r.Endpoints[0].Actions)!=1||r.Endpoints[0].Evidence[0].Status!="not_requested"{t.Fatal(r)}
 a:=ReviewAssignments(w,f,tr,n).Rows[0]
 w,c:=ChangeAssignment(w,f,tr,AssignmentRequest{0,"assign",id,2,"refresh_system",a.Context,"team-1"},n);if c!=200{t.Fatal(c)}
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{0,1,"start",""},n);if c!=200{t.Fatal(c)}
 w,c=ChangeExecution(w,f,tr,ExecutionRequest{1,1,"report_finding","evidence_gap"},n);if c!=200{t.Fatal(c)}
 r=ReviewWorkspaceDiagnosticReport(w,f,tr,n)
 if r.Status!="review_available"||r.Endpoints[0].Conclusion.Facts.Targeted!=1||len(r.Endpoints[0].Activities)!=1||len(r.Endpoints[0].Resolutions)!=1{t.Fatal(r)}
 w,c=ChangeAssignment(w,f,tr,AssignmentRequest{1,"release",id,2,"refresh_system",a.Context,"team-1"},n);if c!=200{t.Fatal(c)}
 r=ReviewWorkspaceDiagnosticReport(w,f,tr,n)
 if r.Status!="review_available"||r.Conclusion.Facts.Historical!=1||r.Endpoints[0].Conclusion.Facts.Findings!=0||len(r.Endpoints[0].Activities)!=0{t.Fatal(r)}
 if r:=ReviewWorkspaceDiagnosticReport(w,f,CollectionTracking{},n);r.Status!="invalid_context"||len(r.Endpoints)!=0{t.Fatal(r)}
}
