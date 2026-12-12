package main

import (
 "bytes"
 "strings"
 "testing"
 "time"
)

func TestUnifiedTemporalEvidence(t *testing.T){
 n:=time.Now().UTC()
 d:=earlyWarningFixture(n,uuid())
 at:=n.Add(-2*time.Minute)
 d.Reliability.Snapshot.Events=[]ReliabilityEvent{boot(1,at),unclean(2,at)}
 e:=ce("Application Error",1000,1,at.Add(-time.Minute))
 e.App,e.Module,e.Exception="demo.exe","demo.dll","c0000005"
 d.Application.Snapshot.Events=[]ReliabilityEvent{e}
 r:=makeUnifiedDiagnostics(d,n)
 v:=r.TemporalEvidence
 if v==nil||v.SourceClass!="synthetic"||v.Status!="review_available"||len(v.Boots)!=1||!v.ResourceEligible||!v.ApplicationEligible{t.Fatal(v)}
 b:=v.Boots[0]
 if b.Before==nil||b.Equal==nil||b.After==nil||len(b.Applications)!=1||b.Applications[0].Relation!="before_boot_observation"{t.Fatal(b)}
 var buf bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&buf,r);e!=nil||!strings.Contains(buf.String(),"Temporal evidence around boot observations"){t.Fatal(e)}
 d.Application.Snapshot.Source=sourceApplication
 v=makeUnifiedDiagnostics(d,n).TemporalEvidence
 if v==nil||v.ApplicationEligible||len(v.Boots)!=1||len(v.Boots[0].Applications)!=0{t.Fatal(v)}
 d.Reliability.Snapshot.Truncated=true
 v=makeUnifiedDiagnostics(d,n).TemporalEvidence
 if v==nil||v.Status!="system_evidence_unavailable"||len(v.Boots)!=0{t.Fatal(v)}
 d.Disabled=true
 if makeUnifiedDiagnostics(d,n).TemporalEvidence!=nil{t.Fatal("disabled endpoint exposed timeline")}
}

func TestUnifiedPriorPressure(t *testing.T){
 n:=time.Now().UTC()
 d:=earlyWarningFixture(n,uuid())
 at:=n.Add(-time.Minute)
 d.Reliability.Snapshot.Events=[]ReliabilityEvent{boot(1,at),unclean(2,at)}
 d.Performance.Snapshot.Samples=[]PerformanceSample{}
 for i:=7;i>=0;i--{d.Performance.Snapshot.Samples=append(d.Performance.Snapshot.Samples,PerformanceSample{n.Add(-time.Duration(i)*time.Minute),9500,1000,8000})}
 r:=makeUnifiedDiagnostics(d,n)
 v:=r.TemporalEvidence
 if v==nil||len(v.Boots)!=1{t.Fatal(v)}
 p:=v.Boots[0].PriorPressure
 if p.SampleCount!=6||p.CPU.Status!="sustained_high_samples_observed"||p.RAM.Status!="no_high_samples_observed_unverified"||p.CPU.LatestQualifyingRun==nil||p.CPU.LatestQualifyingRun.SpanSeconds!=300{t.Fatal(p)}
 var buf bytes.Buffer
 if e:=unifiedDiagnosticTemplate.Execute(&buf,r);e!=nil||!strings.Contains(buf.String(),"Prior sustained resource pressure")||!strings.Contains(buf.String(),"Peak 9500 bp"){t.Fatal(e,buf.String())}
 d.Performance.Snapshot.Source=performanceWindows
 v=makeUnifiedDiagnostics(d,n).TemporalEvidence
 if v==nil||len(v.Boots)!=1||v.Boots[0].PriorPressure.Status!="resource_evidence_unavailable"{t.Fatal(v)}
}
