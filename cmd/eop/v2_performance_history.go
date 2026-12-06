package main

import (
 "context"
 "database/sql"
 "errors"
 "sort"
 "time"
)

type V2HistoryPoint struct {
 At time.Time `json:"at"`
 ReceiptID string `json:"receipt_id"`
}
type V2PerformanceHistory struct {
 Status string `json:"status"`
 Recent []V2HistoryPoint `json:"recent_evidence"`
 Hourly []V2HistoryPoint `json:"hourly_evidence"`
}
type historySample struct{
 kind string
 sample PerformanceSample
 receipt string
}

// Reconstruct only if latest observation matches latest validated snapshot.
// The existing S6 quality checks run again on the combined sample window.
func mergeV2History(d *Device,now time.Time,rows []historySample,conflict bool) V2PerformanceHistory{
 out:=V2PerformanceHistory{Status:"unavailable",Recent:[]V2HistoryPoint{},Hourly:[]V2HistoryPoint{}}
 if d.Performance==nil || d.Disabled{return out}
 q:=managementDeviceCoverage(*d,now)
 if q[0]!="native" && q[0]!="synthetic"{out.Status="latest_not_eligible";return out}
 suppress:=func(status string)V2PerformanceHistory{
  d.Performance=nil;d.CapacityHistory=nil
  out.Status=status;out.Recent=[]V2HistoryPoint{};out.Hourly=[]V2HistoryPoint{}
  return out
 }
 if conflict{return suppress("conflicting_or_uncertain_history")}
 recent,hourly:=[]historySample{},[]historySample{}
 for _,r:=range rows{
  if !uuidRE.MatchString(r.receipt) || r.sample.At.IsZero() || r.sample.At.After(now) || r.sample.At.Before(now.Add(-capacityRetention)) ||
   r.sample.CPU<0 || r.sample.CPU>10000 || r.sample.RAM<0 || r.sample.RAM>10000 || r.sample.Disk<0 || r.sample.Disk>10000{return suppress("invalid_history")}
  switch r.kind{case "recent":recent=append(recent,r);case "hourly":hourly=append(hourly,r);default:return suppress("invalid_history")}
 }
 if len(recent)==0 || len(hourly)==0 || len(recent)>60 || len(hourly)>capacityMaxBuckets{return suppress("history_missing_or_over_limit")}
 sort.Slice(recent,func(i,j int)bool{return recent[i].sample.At.Before(recent[j].sample.At)})
 sort.Slice(hourly,func(i,j int)bool{return hourly[i].sample.At.Before(hourly[j].sample.At)})
 p:=d.Performance.Snapshot
 latest:=p.Samples[len(p.Samples)-1]
 same:=func(a,b PerformanceSample)bool{return a.At.Equal(b.At) && a.CPU==b.CPU && a.RAM==b.RAM && a.Disk==b.Disk}
 if !same(recent[len(recent)-1].sample,latest) || !same(hourly[len(hourly)-1].sample,latest){return suppress("latest_sample_mismatch")}
 p.Samples=[]PerformanceSample{}
 for i,r:=range recent{
  if r.sample.At.Before(now.Add(-30*time.Minute)) || (i>0 && !r.sample.At.After(recent[i-1].sample.At)){return suppress("invalid_history")}
  p.Samples=append(p.Samples,r.sample);out.Recent=append(out.Recent,V2HistoryPoint{r.sample.At,r.receipt})
 }
 h:=[]PerformanceSample{}
 for i,r:=range hourly{
  if i>0 && r.sample.At.Unix()/3600<=hourly[i-1].sample.At.Unix()/3600{return suppress("invalid_history")}
  h=append(h,r.sample);out.Hourly=append(out.Hourly,V2HistoryPoint{r.sample.At,r.receipt})
 }
 if validatePerformance(p,d.Performance.ReceivedAt)!=nil{return suppress("invalid_history")}
 d.Performance=&StoredPerformance{Snapshot:p,ReceivedAt:d.Performance.ReceivedAt}
 d.CapacityHistory=h
 out.Status="bounded_history_available"
 return out
}

func readV2History(ctx context.Context,tx *sql.Tx,tenant string,d *Device,now time.Time)(V2PerformanceHistory,error){
 if d.Performance==nil || d.Disabled{return mergeV2History(d,now,nil,false),nil}
 q:=managementDeviceCoverage(*d,now)
 if q[0]!="native" && q[0]!="synthetic"{return mergeV2History(d,now,nil,false),nil}
 rows,e:=tx.QueryContext(ctx,`SELECT kind,sample_at,cpu,ram,disk,receipt_id::text FROM nexvanta.diagnostic_performance_history($1::uuid,$2::uuid,$3::text,$4::timestamptz)`,tenant,d.ID,d.Performance.Snapshot.Source,now)
 if e!=nil{return V2PerformanceHistory{},errors.New("performance history unavailable")}
 defer rows.Close()
 all:=[]historySample{};conflict:=false
 for rows.Next(){
  var kind string;var at sql.NullTime;var cpu,ram,disk sql.NullInt64;var id sql.NullString
  if e=rows.Scan(&kind,&at,&cpu,&ram,&disk,&id);e!=nil{return V2PerformanceHistory{},errors.New("invalid performance history")}
  if kind=="conflict"{if conflict || len(all)!=0 || at.Valid || cpu.Valid || ram.Valid || disk.Valid || id.Valid{return V2PerformanceHistory{},errors.New("invalid conflict marker")};conflict=true;continue}
  if conflict || len(all)>=398 || !at.Valid || !cpu.Valid || !ram.Valid || !disk.Valid || !id.Valid{return V2PerformanceHistory{},errors.New("invalid history row")}
  all=append(all,historySample{kind,PerformanceSample{at.Time,int(cpu.Int64),int(ram.Int64),int(disk.Int64)},id.String})
 }
 if rows.Err()!=nil{return V2PerformanceHistory{},errors.New("performance history read failed")}
 return mergeV2History(d,now,all,conflict),nil
}
