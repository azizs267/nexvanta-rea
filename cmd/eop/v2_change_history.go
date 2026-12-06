package main

import (
 "bytes"
 "context"
 "database/sql"
 "errors"
 "time"

 "eop.local/s1lab/internal/telemetry"
)

type V2ChangeReview struct {
 Stream string `json:"stream"`
 Status string `json:"status"`
 Latest *V2EvidenceReference `json:"latest,omitempty"`
 Previous *V2EvidenceReference `json:"previous,omitempty"`
 Added int `json:"newly_observed_count"`
 Removed int `json:"no_longer_observed_count"`
 ChangedCounters []string `json:"changed_counters,omitempty"`
}
type changeSnapshot struct{ref V2EvidenceReference;body []byte}

// Compare adjacent distinct collection times only. Exact repeat bodies may
// collapse; different bytes at either timestamp conservatively block review.
func compareV2Change(d *Device,class string,now time.Time,latest V2EvidenceReference,rows []changeSnapshot,overflow bool)(V2ChangeReview,error){
 out:=V2ChangeReview{Stream:latest.Stream,Status:"not_comparable",Latest:&latest}
 if overflow{out.Status="history_over_limit";return out,nil}
 if len(rows)==0 || len(rows)>64{return out,errors.New("missing or invalid change history")}
 if rows[0].ref.ReceiptID!=latest.ReceiptID || !rows[0].ref.CollectedAt.Equal(latest.CollectedAt) || !rows[0].ref.AcceptedAt.Equal(latest.AcceptedAt){return out,errors.New("latest change evidence mismatch")}
 var prior *changeSnapshot
 for i,r:=range rows{
  if r.ref.Stream!=latest.Stream || r.ref.Source!=latest.Source || !uuidRE.MatchString(r.ref.ReceiptID) ||
   r.ref.CollectedAt.After(latest.CollectedAt) || r.ref.CollectedAt.Before(latest.CollectedAt.Add(-24*time.Hour)) ||
   r.ref.AcceptedAt.After(now) || (i>0 && r.ref.CollectedAt.After(rows[i-1].ref.CollectedAt)) ||
   telemetry.ValidateStream(r.ref.Stream,r.body,r.ref.CollectedAt)!=nil{return out,errors.New("invalid change history")}
  if r.ref.CollectedAt.Equal(latest.CollectedAt){
   if !bytes.Equal(r.body,rows[0].body){out.Status="conflicting_snapshot";return out,nil}
   continue
  }
  if prior==nil{v:=r;prior=&v;continue}
  if r.ref.CollectedAt.Equal(prior.ref.CollectedAt) && !bytes.Equal(r.body,prior.body){out.Status="conflicting_snapshot";return out,nil}
 }
 if prior==nil{out.Status="previous_snapshot_missing";return out,nil}
 p:=prior.ref
 out.Previous=&p
 if latest.CollectedAt.After(latest.AcceptedAt) || p.CollectedAt.After(p.AcceptedAt) || p.AcceptedAt.After(latest.AcceptedAt) ||
 latest.CollectedAt.After(now) || now.Sub(latest.CollectedAt)>24*time.Hour || now.Sub(latest.AcceptedAt)>24*time.Hour ||
 latest.AcceptedAt.Sub(p.AcceptedAt)>24*time.Hour {out.Status="stale_or_unordered_snapshot";return out,nil}
 // Decode the baseline through the same validator; do not skip incomplete
 // previous snapshots in search of an apparently comparable older pair.
 prev:=Device{ID:d.ID}
 if p.Stream=="drivers" || p.Stream=="software"{
  // History reader deliberately does not supply a separate coverage assertion.
  // Derive it from validated body; compare only complete observations.
  p.Coverage="complete"
  if e:=applyV2Evidence(&prev,class,p,prior.body);e!=nil{
   prev=Device{ID:d.ID};p.Coverage="incomplete"
   if e=applyV2Evidence(&prev,class,p,prior.body);e!=nil{return out,e}
  }
 }else{p.Coverage="observed";if e:=applyV2Evidence(&prev,class,p,prior.body);e!=nil{return out,e}}
 out.Previous=&p
 switch p.Stream{
 case "drivers":
  candidate:=*d;candidate.PreviousDrivers=prev.Drivers
  r:=makeDriverReport(candidate,now)
  out.Status=r.ChangeStatus
  if r.Status!="available"{out.Status=r.Status}
  if r.ChangeStatus=="tuple_difference_observed" || r.ChangeStatus=="no_tuple_difference"{d.PreviousDrivers=prev.Drivers;out.Added=len(r.Added);out.Removed=len(r.Removed)}
 case "software":
  candidate:=*d;candidate.PreviousSoftware=prev.Software
  r:=makeSoftwareReport(candidate,now)
  out.Status=r.ChangeStatus
  if r.Status!="available"{out.Status=r.Status}
  if r.ChangeStatus=="tuple_difference_observed" || r.ChangeStatus=="no_tuple_difference"{d.PreviousSoftware=prev.Software;out.Added=len(r.Added);out.Removed=len(r.Removed)}
 case "inventory":
  if d.Inventory==nil || prev.Inventory==nil{return out,errors.New("missing inventory")}
  a,b:=d.Inventory.Snapshot,prev.Inventory.Snapshot
  out.ChangedCounters=[]string{}
  if a.VisibleLogicalCPUs!=b.VisibleLogicalCPUs{out.ChangedCounters=append(out.ChangedCounters,"process_visible_logical_cpus")}
  if a.OSVisibleRAMBytes!=b.OSVisibleRAMBytes{out.ChangedCounters=append(out.ChangedCounters,"os_visible_ram_bytes")}
  if a.OSVolumeCallerTotalBytes!=b.OSVolumeCallerTotalBytes{out.ChangedCounters=append(out.ChangedCounters,"os_volume_caller_total_bytes")}
  out.Status="no_counter_difference";if len(out.ChangedCounters)>0{out.Status="counter_difference_observed"}
 default:return out,errors.New("unsupported change stream")
 }
 return out,nil
}

func readV2Changes(ctx context.Context,tx *sql.Tx,tenant,class string,d *Device,now time.Time,refs []V2EvidenceReference)([]V2ChangeReview,error){
 out:=[]V2ChangeReview{}
 if d.Disabled{return out,nil}
 for _,ref:=range refs{
  if ref.Stream!="drivers" && ref.Stream!="software" && ref.Stream!="inventory"{continue}
  rows,e:=tx.QueryContext(ctx,`SELECT kind,receipt_id::text,collected_at,accepted_at,payload FROM nexvanta.diagnostic_change_history($1::uuid,$2::uuid,$3::text,$4::text,$5::uuid)`,tenant,d.ID,ref.Stream,ref.Source,ref.ReceiptID)
  if e!=nil{return nil,errors.New("change history unavailable")}
  all:=[]changeSnapshot{};overflow:=false
  for rows.Next(){
   var kind string;var id sql.NullString;var at,accepted sql.NullTime;var b []byte
   if e=rows.Scan(&kind,&id,&at,&accepted,&b);e!=nil{rows.Close();return nil,errors.New("invalid change row")}
   if kind=="overflow" && !overflow && len(all)==0 && !id.Valid && !at.Valid && !accepted.Valid && b==nil{overflow=true;continue}
   if kind!="snapshot" || overflow || len(all)>=64 || !id.Valid || !at.Valid || !accepted.Valid || len(b)==0{rows.Close();return nil,errors.New("invalid change row")}
   all=append(all,changeSnapshot{V2EvidenceReference{Stream:ref.Stream,Source:ref.Source,ReceiptID:id.String,CollectedAt:at.Time,AcceptedAt:accepted.Time},b})
  }
  e=rows.Err();rows.Close();if e!=nil{return nil,errors.New("change history read failed")}
  r,e:=compareV2Change(d,class,now,ref,all,overflow);if e!=nil{return nil,e}
  out=append(out,r)
 }
 return out,nil
}
