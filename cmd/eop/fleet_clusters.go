package main

import (
	"time"

	"eop.local/s1lab/internal/restartknowledge"
)

// Reuse the existing strict per-device source and numeric-signature gates.
// This is an authorized lab-only aggregate, not a new tenant query or job.
func makeFleetClusterReview(s State, now time.Time) restartknowledge.FleetClusterReview {
	if len(s.Devices) > restartknowledge.PeerSignatureLimit {
		return restartknowledge.EmptyFleetClusterReview("scan_limit_exceeded", len(s.Devices))
	}
	rows := []restartknowledge.PeerSignatureInput{}
	excluded := 0
	for id, d := range s.Devices {
		row, ok := peerSignatureInput(d, id, now)
		if !ok {
			excluded++
			continue
		}
		rows = append(rows, row)
	}
	return restartknowledge.SummarizeFleetClusters(rows, excluded)
}
