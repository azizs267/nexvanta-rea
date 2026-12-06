package main

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// A bounded synthetic lab baseline, not an end-to-end capacity test.
// Every device has the same fixture shape; there is no network, tenant
// contention, real Windows collection or production retention distribution.
func architectureBenchmarkState(n int, now time.Time) State {
	s:=State{Tenant:uuid(),Site:uuid(),Devices:make(map[string]Device,n)}
	for i:=0;i<n;i++ {
		id:=uuid()
		d:=earlyWarningFixture(now,id)
		d.LastSeen=&now
		s.Devices[id]=d
	}
	return s
}

func BenchmarkArchitectureBaseline(b *testing.B) {
	for _,size:=range []int{100,1000,10000} {
		b.Run(fmt.Sprintf("devices_%d",size),func(b *testing.B){
			now:=time.Date(2026,1,1,12,0,0,0,time.UTC)
			s:=architectureBenchmarkState(size,now)
			var id string
			for k:=range s.Devices {id=k;break}
			b.Run("clone_and_encode_heartbeat",func(b *testing.B){
				b.ReportAllocs()
				b.ResetTimer()
				for i:=0;i<b.N;i++ {
					next:=clone(s)
					d:=next.Devices[id];d.LastSeen=&now;next.Devices[id]=d
					data,e:=json.MarshalIndent(next,"","  ")
					if e!=nil {b.Fatal(e)}
					b.SetBytes(int64(len(data)))
				}
			})
			b.Run("persist_heartbeat",func(b *testing.B){
				st:=&store{dir:b.TempDir(),s:s}
				if e:=st.save(s);e!=nil {b.Fatal(e)}
				b.ReportAllocs()
				b.ResetTimer()
				for i:=0;i<b.N;i++ {
					next:=clone(st.s)
					d:=next.Devices[id];d.LastSeen=&now;next.Devices[id]=d
					if e:=st.save(next);e!=nil {b.Fatal(e)}
				}
			})
			b.Run("fleet_application_scan",func(b *testing.B){
				b.ReportAllocs()
				b.ResetTimer()
				for i:=0;i<b.N;i++ {
					r:=scanFleetReport(s.Devices,now,fleetMaxGroups)
					if r.Status=="scan_limit_exceeded" {b.Fatal(r.Status)}
				}
			})
			b.Run("operations_report",func(b *testing.B){
				b.ReportAllocs()
				b.ResetTimer()
				for i:=0;i<b.N;i++ {
					r:=makeOperationsCenter(s,nil,now)
					if r.Management==nil || r.Registered!=size {b.Fatal(r.Status)}
				}
			})
		})
	}
}
