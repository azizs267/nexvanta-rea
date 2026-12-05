//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

func collectInventory() (InventorySnapshot, error) {
	var out InventorySnapshot
	out.VisibleLogicalCPUs = runtime.NumCPU()
	var m memoryStatus
	m.Length = uint32(unsafe.Sizeof(m))
	k := syscall.NewLazyDLL("kernel32.dll")
	r, _, _ := k.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 || m.TotalPhys == 0 {
		return out, errors.New("GlobalMemoryStatusEx failed")
	}
	out.OSVisibleRAMBytes = m.TotalPhys
	dir, e := systemDirectory()
	if e != nil {
		return out, e
	}
	vol := filepath.VolumeName(dir)
	if len(vol) != 2 || vol[1] != ':' {
		return out, errors.New("unsupported OS volume")
	}
	root, e := syscall.UTF16PtrFromString(vol + "\\")
	if e != nil {
		return out, e
	}
	var available, total, free uint64
	r, _, _ = k.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&available)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 || total == 0 {
		return out, errors.New("GetDiskFreeSpaceExW failed")
	}
	out.OSVolumeCallerTotalBytes = total
	out.CollectedAt = time.Now().UTC()
	return out, nil
}
