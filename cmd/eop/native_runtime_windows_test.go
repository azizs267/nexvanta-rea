//go:build windows

package main

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// Read-only host API sampling. No event injection, restart or system changes.
func TestNativeWindowsCounters(t *testing.T) {
	if os.Getenv("NEXVANTA_NATIVE_WINDOWS_CI")!="1" {t.Skip("explicit disposable Windows CI opt-in required")}
	var before,after runtime.MemStats
	runtime.ReadMemStats(&before)
	start:=time.Now()
	p,e:=collectPerformance()
	if e!=nil {t.Fatal("native performance API failed")}
	if e=validatePerformance(PerformanceSnapshot{uuid(),performanceWindows,p.At,[]PerformanceSample{p}},time.Now().UTC());e!=nil {t.Fatal("native performance validation failed")}
	in,e:=collectInventory()
	if e!=nil {t.Fatal("native inventory API failed")}
	in.DeviceID=uuid();in.Source=inventoryWindows
	if validateInventory(in,time.Now().UTC())!=nil {t.Fatal("native inventory validation failed")}
	runtime.ReadMemStats(&after)
	t.Logf("NATIVE_COUNTER_SAMPLE wall_ms=%.2f go_allocated_bytes=%d go_heap_end_bytes=%d logical_cpus=%d go=%s",float64(time.Since(start))/float64(time.Millisecond),after.TotalAlloc-before.TotalAlloc,after.HeapAlloc,runtime.NumCPU(),runtime.Version())
}
