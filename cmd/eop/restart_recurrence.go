package main

import (
 "sort"
 "time"
)

// RestartRecurrenceInterval measures spacing between observed boot anchors,
// never uptime, failure onset, or predicted time to the next failure.
type RestartRecurrenceInterval struct {
 EarlierAt time.Time `json:"earlier_boot_at"`
 LaterAt time.Time `json:"later_boot_at"`
 EarlierRecord uint64 `json:"earlier_boot_record"`
 LaterRecord uint64 `json:"later_boot_record"`
 GapSeconds int64 `json:"gap_seconds"`
}

// Only complete candidate associations are eligible. Keep different failure
// signatures separate; do not bridge ambiguous or unassigned boot evidence.
func restartRecurrenceIntervals(r *RestartInvestigationReport) []RestartRecurrenceInterval {
 out := []RestartRecurrenceInterval{}
 if r == nil || len(r.UnassignedRecords) != 0 || (r.Status != "candidate_review" && r.Status != "repeated_unexpected_candidates") {
  return out
 }
 boots := append([]RestartBootDossier(nil), r.Boots...)
 sort.SliceStable(boots, func(i,j int) bool { return boots[i].At.Before(boots[j].At) })
 for i:=1; i<len(boots); i++ {
  a,b:=boots[i-1],boots[i]
  if a.Classification!="bugcheck_associated" || b.Classification!="bugcheck_associated" || a.SignatureStatus!="single_reported_code" || b.SignatureStatus!="single_reported_code" || len(a.Signatures)!=1 || len(b.Signatures)!=1 || len(a.BootRecords)!=1 || len(b.BootRecords)!=1 { continue }
  if a.Signatures[0].Code==0 || a.Signatures[0].Code!=b.Signatures[0].Code || a.BootRecords[0]==0 || b.BootRecords[0]==0 || a.BootRecords[0]==b.BootRecords[0] || a.At.IsZero() || !b.At.After(a.At) { continue }
  // Tied anchors have no reliable ordering, even if a neighboring pair is distinct.
  if (i>=2 && boots[i-2].At.Equal(a.At)) || (i+1<len(boots) && boots[i+1].At.Equal(b.At)) { continue }
  out=append(out,RestartRecurrenceInterval{a.At,b.At,a.BootRecords[0],b.BootRecords[0],int64(b.At.Sub(a.At)/time.Second)})
 }
 return out
}
