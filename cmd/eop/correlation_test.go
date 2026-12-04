package main

import (
	"testing"
	"time"
)

func ce(p string, id int, r uint64, t time.Time) ReliabilityEvent {
	return ReliabilityEvent{Provider: p, EventID: id, RecordID: r, At: t}
}
func boot(r uint64, t time.Time) ReliabilityEvent {
	return ce("Microsoft-Windows-Kernel-General", 12, r, t)
}
func unclean(r uint64, t time.Time) ReliabilityEvent {
	return ce("Microsoft-Windows-Kernel-Power", 41, r, t)
}
func intent(r uint64, t time.Time) ReliabilityEvent { return ce("User32", 1074, r, t) }
func TestCorrelationDistinct(t *testing.T) {
	n := time.Now()
	a := n.Add(-4 * time.Hour)
	b := n.Add(-time.Hour)
	c := correlateBoots([]ReliabilityEvent{unclean(5, b), boot(1, a), unclean(2, a), ce("EventLog", 6008, 3, a.Add(time.Minute)), boot(4, b)}, n, n, false)
	if len(c.Candidates) != 2 || c.Unexpected24h != 2 || !c.RepeatedPattern || len(c.Candidates[0].UncleanRecords) != 2 {
		t.Fatal(c)
	}
}
func TestCorrelationNoAnchors(t *testing.T) {
	n := time.Now()
	c := correlateBoots([]ReliabilityEvent{unclean(1, n.Add(-time.Hour)), unclean(2, n.Add(-2*time.Hour))}, n, n, false)
	if c.RepeatedPattern || c.Unexpected24h != 0 || len(c.Unassigned) != 2 {
		t.Fatal(c)
	}
}
func TestCorrelationIntentConflict(t *testing.T) {
	n := time.Now()
	b := n.Add(-time.Hour)
	e := []ReliabilityEvent{intent(1, b.Add(-time.Minute)), boot(2, b)}
	c := correlateBoots(e, n, n, false)
	if c.Candidates[0].Classification != "restart_intent_observed" || c.Unexpected24h != 0 {
		t.Fatal(c)
	}
	c = correlateBoots(append(e, unclean(3, b)), n, n, false)
	if c.Candidates[0].Classification != "conflicting_restart_evidence" || c.Unexpected24h != 0 {
		t.Fatal(c)
	}
}
func TestCorrelationAmbiguous(t *testing.T) {
	n := time.Now()
	b := n.Add(-time.Hour)
	for _, d := range []time.Duration{time.Minute, 8 * time.Minute} {
		c := correlateBoots([]ReliabilityEvent{boot(1, b), boot(2, b.Add(d)), unclean(3, b.Add(5*time.Minute))}, n, n, false)
		if c.Unexpected24h != 0 || len(c.Unassigned) != 1 || c.RepeatedPattern {
			t.Fatal(c)
		}
	}
}
func TestCorrelationFreshness(t *testing.T) {
	n := time.Now()
	a := n.Add(-2 * time.Hour)
	b := n.Add(-time.Hour)
	e := []ReliabilityEvent{boot(1, a), unclean(2, a), boot(3, b), unclean(4, b)}
	for _, c := range []BootCorrelation{correlateBoots(e, n, n, true), correlateBoots(e, n, n.Add(time.Hour), false), correlateBoots(e, n, n.Add(-time.Minute), false)} {
		if c.RepeatedPattern {
			t.Fatal(c)
		}
	}
	a = n.Add(-25 * time.Hour)
	c := correlateBoots([]ReliabilityEvent{boot(1, a), unclean(2, a), boot(3, b), unclean(4, b)}, n, n, false)
	if c.Unexpected24h != 1 || c.RepeatedPattern {
		t.Fatal(c)
	}
}
func TestCorrelationBugcheck(t *testing.T) {
	n := time.Now()
	b := n.Add(-time.Hour)
	e := unclean(2, b)
	code := uint32(159)
	e.Bugcheck = &code
	r := makeReport(uuid(), &StoredReliability{Snapshot: ReliabilitySnapshot{DeviceID: uuid(), Source: sourceFixture, CollectedAt: n, Events: []ReliabilityEvent{boot(1, b), e}}}, n)
	if r.RootCause != "unknown" || r.Correlation.Candidates[0].Classification != "bugcheck_associated" || len(r.Correlation.Hypotheses) != 1 || r.Correlation.Hypotheses[0].Evidence[0] != 2 {
		t.Fatal(r)
	}
}
func TestCorrelationFuture(t *testing.T) {
	n := time.Now()
	c := correlateBoots([]ReliabilityEvent{boot(1, n.Add(-time.Minute)), unclean(2, n.Add(time.Minute))}, n, n, false)
	if c.Unexpected24h != 0 || len(c.Unassigned) != 1 {
		t.Fatal(c)
	}
}
