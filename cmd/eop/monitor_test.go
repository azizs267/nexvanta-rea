package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitorRetryBound(t *testing.T) {
	for i, want := range []time.Duration{15, 30, 60, 120, 120, 120} {
		if got := retryDelay(i+1, 15*time.Second, 120*time.Second); got != want*time.Second {
			t.Fatalf("failure %d: %v", i+1, got)
		}
	}
}
func TestMonitorRetryAndRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var calls int
	var results []bool
	runMonitorJob(ctx, monitorJob{"test", time.Millisecond, func() error {
		calls++
		if calls < 3 {
			return errors.New("offline")
		}
		return nil
	}}, time.Millisecond, 4*time.Millisecond, func(_ string, ok bool) {
		results = append(results, ok)
		if ok {
			cancel()
		}
	})
	if calls != 3 || len(results) != 3 || results[0] || results[1] || !results[2] {
		t.Fatalf("calls=%d results=%v", calls, results)
	}
}
func TestMonitorIndependentJobs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var beats atomic.Int32
	var slow atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runMonitorJobs(ctx, []monitorJob{{"slow", time.Hour, func() error { slow.Add(1); close(entered); <-release; return nil }}, {"heartbeat", time.Millisecond, func() error {
			<-entered
			if beats.Add(1) == 3 {
				cancel()
			}
			return nil
		}}}, time.Millisecond, time.Millisecond, func(string, bool) {})
		close(done)
	}()
	select {
	case <-entered:
	case <-ctx.Done():
	}
	<-ctx.Done()
	close(release)
	<-done
	if beats.Load() != 3 || slow.Load() != 1 {
		t.Fatalf("heartbeat=%d slow=%d", beats.Load(), slow.Load())
	}
}
func TestMonitorCancelledNoExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runMonitorJob(ctx, monitorJob{"x", time.Second, func() error { t.Fatal("executed after cancel"); return nil }}, time.Second, time.Second, func(string, bool) {})
}
func TestCollectionLockExcludesWriter(t *testing.T) {
	dir := t.TempDir()
	err := withCollectionLock(dir, func() error {
		if err := withCollectionLock(dir, func() error { t.Fatal("second writer ran"); return nil }); !os.IsExist(errors.Unwrap(err)) {
			t.Fatalf("expected lock conflict: %v", err)
		}
		return errors.New("test failure")
	})
	if err == nil {
		t.Fatal("missing error")
	}
	if _, err := os.Stat(filepath.Join(dir, "collection.lock")); !os.IsNotExist(err) {
		t.Fatal("lock not cleaned")
	}
	if err := withCollectionLock(dir, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}
func TestMonitorUnsupportedOS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows check")
	}
	if monitorAgent(t.TempDir()) == nil {
		t.Fatal("unexpected success")
	}
}

func TestMonitorMTLSRecovery(t *testing.T) {
	dir, a, s, c, token := lab(t)
	out, dc, _ := device(t, dir, s, c, token)
	defer dc.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	h := beat(out.DeviceID)
	calls := 0
	var results []bool
	runMonitorJob(ctx, monitorJob{"heartbeat", time.Millisecond, func() error {
		calls++
		var p Presence
		if calls == 1 {
			return post(c, s.URL+"/agent/v1/heartbeat", "", h, &p, 200)
		}
		return post(dc, s.URL+"/agent/v1/heartbeat", "", h, &p, 200)
	}}, time.Millisecond, 4*time.Millisecond, func(_ string, ok bool) {
		results = append(results, ok)
		if ok {
			cancel()
		}
	})
	if calls != 2 || len(results) != 2 || results[0] || !results[1] || a.views()[0].Presence != "online" {
		t.Fatalf("calls=%d results=%v", calls, results)
	}
}
