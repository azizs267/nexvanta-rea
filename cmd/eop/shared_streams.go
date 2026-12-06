package main

import "eop.local/s1lab/internal/telemetry"

// Keep v1 named types and existing wire formats. Convert losslessly to
// identity-free shared bodies; nil slices remain invalid, empty slices valid
// only where the original contract permits them.
func sharedEvents(source string,events []ReliabilityEvent,truncated bool) telemetry.Events{
	p:=telemetry.Events{Source:source,Truncated:truncated}
	if events!=nil {p.Events=make([]telemetry.ReliabilityEvent,len(events));for i,e:=range events{p.Events[i]=telemetry.ReliabilityEvent(e)}}
	return p
}
func sharedInventory(s InventorySnapshot)telemetry.Inventory{
	return telemetry.Inventory{Source:s.Source,VisibleLogicalCPUs:s.VisibleLogicalCPUs,OSVisibleRAMBytes:s.OSVisibleRAMBytes,OSVolumeCallerTotalBytes:s.OSVolumeCallerTotalBytes}
}
func sharedDrivers(s DriverSnapshot)telemetry.Drivers{
	p:=telemetry.Drivers{Source:s.Source,Complete:s.Complete}
	if s.Drivers!=nil{p.Drivers=make([]telemetry.DriverTuple,len(s.Drivers));for i,d:=range s.Drivers{p.Drivers[i]=telemetry.DriverTuple(d)}}
	return p
}
func sharedSoftware(s SoftwareSnapshot)telemetry.Software{
	p:=telemetry.Software{Source:s.Source,Complete:s.Complete}
	if s.Software!=nil{p.Software=make([]telemetry.SoftwareTuple,len(s.Software));for i,d:=range s.Software{p.Software[i]=telemetry.SoftwareTuple(d)}}
	return p
}
