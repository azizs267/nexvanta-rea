//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

type memoryStatus struct {
	Length, Load                                                                          uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirtual, AvailVirtual, AvailExtended uint64
}

func fileTicks(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
func systemTimes() (idle, kernel, user uint64, err error) {
	var i, k, u syscall.Filetime
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemTimes").Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0, 0, 0, errors.New("GetSystemTimes failed")
	}
	return fileTicks(i), fileTicks(k), fileTicks(u), nil
}
func collectPerformance() (PerformanceSample, error) {
	var p PerformanceSample
	i, k, u, e := systemTimes()
	if e != nil {
		return p, e
	}
	time.Sleep(time.Second)
	i2, k2, u2, e := systemTimes()
	if e != nil {
		return p, e
	}
	p.CPU, e = cpuBasisPoints(i, k, u, i2, k2, u2)
	if e != nil {
		return p, e
	}
	var m memoryStatus
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return p, errors.New("GlobalMemoryStatusEx failed")
	}
	p.RAM, e = usedBasisPoints(m.TotalPhys, m.AvailPhys)
	if e != nil {
		return p, e
	}
	dir, e := systemDirectory()
	if e != nil {
		return p, e
	}
	vol := filepath.VolumeName(dir)
	if len(vol) != 2 || vol[1] != ':' {
		return p, errors.New("unsupported OS volume")
	}
	root, e := syscall.UTF16PtrFromString(vol + `\`)
	if e != nil {
		return p, e
	}
	var available, total, free uint64
	r, _, _ = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(&available)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return p, errors.New("GetDiskFreeSpaceExW failed")
	}
	p.Disk, e = usedBasisPoints(total, available)
	if e != nil {
		return p, e
	}
	p.At = time.Now().UTC()
	return p, nil
}
