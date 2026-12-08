package main

import (
 "fmt"
 "sort"
 "time"
)

const restartSignatureVersion="windows-bugcheck-review.1"
const bugcheckReferenceBase="https://learn.microsoft.com/en-us/windows-hardware/drivers/debugger/"
type restartSignatureEntry struct{
 name,area,meaning,next,reference string
}
// Curated review guidance, not a diagnosis or a remote knowledge lookup.
// References are fixed Microsoft Learn pages, never derived from telemetry.
var restartSignatureCatalog=map[uint32]restartSignatureEntry{
 0x9f:{"DRIVER_POWER_STATE_FAILURE","driver_power_transition","A driver power transition failed to complete correctly.","Review authorized dump power request and device stack details; compare sleep/resume and driver change history.","bug-check-0x9f--driver-power-state-failure"},
 0x124:{"WHEA_UNCORRECTABLE_ERROR","hardware_error_reporting","Windows reported a fatal hardware error through WHEA.","Inspect the authorized WHEA error record and independent hardware/firmware evidence before identifying a component.","bug-check-0x124---whea-uncorrectable-error"},
 0x116:{"VIDEO_TDR_FAILURE","graphics_timeout","Display timeout recovery did not succeed.","Compare graphics dump context, display driver version and independent GPU temperature/power evidence.","bug-check-0x116---video-tdr-failure"},
 0x1a:{"MEMORY_MANAGEMENT","memory_management","Windows detected a severe memory-management error.","Review bugcheck parameters and dump details; obtain approved memory diagnostics before attributing the issue to RAM.","bug-check-0x1a--memory-management"},
 0x133:{"DPC_WATCHDOG_VIOLATION","kernel_latency","The kernel watchdog detected excessive execution time.","Review authorized dump stack and DPC/interrupt timing evidence; compare verified driver history.","bug-check-0x133-dpc-watchdog-violation"},
 0x7e:{"SYSTEM_THREAD_EXCEPTION_NOT_HANDLED","kernel_exception","A system thread encountered an unhandled exception.","Inspect exception parameters and authorized dump stack to identify the failing execution path.","bug-check-0x7e--system-thread-exception-not-handled"},
}
type RestartSignatureReview struct{
 Code uint32 `json:"code"`
 Hex string `json:"hex"`
 Name string `json:"name"`
 Area string `json:"review_area"`
 Meaning string `json:"marker_meaning"`
 NextCheck string `json:"next_check"`
 Reference string `json:"reference,omitempty"`
 RecordIDs []uint64 `json:"record_ids"`
}
func lookupRestartSignature(code uint32)RestartSignatureReview{
 r:=RestartSignatureReview{Code:code,Hex:fmt.Sprintf("0x%08X",code),Name:"Unmapped stop code",Area:"unclassified",Meaning:"Nonzero numeric bugcheck value; no curated mapping.",NextCheck:"Review the original event and authorized dump against the official stop-code reference.",RecordIDs:[]uint64{}}
 if e,ok:=restartSignatureCatalog[code];ok{
  r.Name=e.name;r.Area=e.area;r.Meaning=e.meaning;r.NextCheck=e.next;r.Reference=bugcheckReferenceBase+e.reference
 }
 return r
}
func reviewRestartSignatures(b RestartBootDossier,events []ReliabilityEvent)(string,[]RestartSignatureReview){
 out:=[]RestartSignatureReview{}
 if b.Classification!="bugcheck_associated"{return "not_applicable",out}
 for _,code:=range b.BugcheckCodes{
  if code==0{continue}
  x:=lookupRestartSignature(code)
  for _,e:=range events{
   if e.Bugcheck!=nil&&*e.Bugcheck==code&&restartIntersects([]uint64{e.RecordID},b.BugcheckRecords){x.RecordIDs=append(x.RecordIDs,e.RecordID)}
  }
  if len(x.RecordIDs)==0{continue}
  sort.Slice(x.RecordIDs,func(i,j int)bool{return x.RecordIDs[i]<x.RecordIDs[j]})
  out=append(out,x)
 }
 switch len(out){
 case 0:return "numeric_code_unavailable",out
 case 1:return "single_reported_code",out
 default:return "multiple_reported_codes_unresolved",out
 }
}
type RestartSignaturePattern struct{
 Code uint32 `json:"code"`
 Hex string `json:"hex"`
 Name string `json:"name"`
 CandidateCount int `json:"candidate_count"`
 BootRecords []uint64 `json:"boot_records"`
 NextCheck string `json:"next_check"`
}
type RestartUpdateContext struct{
 At time.Time `json:"prior_update_at"`
 RecordIDs []uint64 `json:"update_record_ids"`
 GapSeconds int64 `json:"gap_seconds"`
 EarlierSameCodeBootRecords []uint64 `json:"earlier_same_code_boot_records"`
 Interpretation string `json:"interpretation"`
}
func enrichRestartPatterns(r *RestartInvestigationReport,sys *StoredReliability,now time.Time){
 if r==nil||sys==nil||len(r.UnassignedRecords)>0{return}
 // Only uniquely associated boot candidates with one reported code count.
 // Multiple events for one boot are not multiple failures.
 groups:=map[uint32][]uint64{}
 for _,b:=range r.Boots{
  if b.SignatureStatus!="single_reported_code"||len(b.BootRecords)!=1{continue}
  code:=b.Signatures[0].Code
  if !restartIntersects(groups[code],b.BootRecords){groups[code]=append(groups[code],b.BootRecords...)}
 }
 var codes []uint32
 for code,ids:=range groups{if len(ids)>=2{codes=append(codes,code)}}
 sort.Slice(codes,func(i,j int)bool{return codes[i]<codes[j]})
 for _,code:=range codes{
  x:=lookupRestartSignature(code)
  r.RepeatedSignatures=append(r.RepeatedSignatures,RestartSignaturePattern{code,x.Hex,x.Name,len(groups[code]),groups[code],x.NextCheck})
 }
 // Reuse strict prior-update associations, without assuming actual update
 // identity, installation time or failure onset. Earlier same-code boot
 // observations are counter-context for a new-update explanation.
 changes:=makeChangeReport(sys.Snapshot.DeviceID,sys,nil,now)
 for i:=range r.Boots{
  b:=&r.Boots[i]
  if b.Classification!="bugcheck_associated"&&b.Classification!="unclean_associated"{continue}
  for _,l:=range changes.Links{
   if l.Channel!="System"||!l.At.Equal(b.At)||!restartIntersects(l.Records,b.BootRecords){continue}
   x:=&RestartUpdateContext{At:l.PriorUpdateAt,RecordIDs:l.PriorUpdateRecords,GapSeconds:l.GapSeconds,EarlierSameCodeBootRecords:[]uint64{},Interpretation:"Update marker preceded boot observation; update identity and causation unverified."}
   if b.SignatureStatus=="single_reported_code"{
    for _,earlier:=range r.Boots{
     if earlier.At.Before(l.PriorUpdateAt)&&earlier.SignatureStatus=="single_reported_code"&&earlier.Signatures[0].Code==b.Signatures[0].Code{
      x.EarlierSameCodeBootRecords=append(x.EarlierSameCodeBootRecords,earlier.BootRecords...)
     }
    }
   }
   if len(x.EarlierSameCodeBootRecords)>0{x.Interpretation+=" Same numeric code was observed before this update marker; a claim that the update introduced the signature is weakened."}
   b.UpdateContext=x
   break
  }
 }
}
