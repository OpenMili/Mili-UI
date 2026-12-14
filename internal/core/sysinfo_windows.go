package core

import (
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32             = windows.NewLazySystemDLL("kernel32.dll")
	getSystemTimes       = kernel32.NewProc("GetSystemTimes")
	globalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	cpuSample            struct {
		sync.Mutex
		total, idle uint64
		percent     float64
	}
)

func readHostMemAndUptime(_ int64) (int64, int64, string) {
	// MEMORYSTATUSEX includes five more 64-bit fields after the physical memory totals.
	var status struct {
		length, load uint32
		total, free  uint64
		_            [5]uint64
	}
	status.length = uint32(unsafe.Sizeof(status))
	uptime := formatDurationShort(int64(windows.DurationSinceBoot() / time.Second))
	if ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status))); ok == 0 || status.free > status.total {
		return 0, 0, uptime
	}
	return int64((status.total - status.free) >> 20), int64(status.total >> 20), uptime
}

func readDiskStats(dir string) (float64, float64) {
	full, err := filepath.Abs(dir)
	if err != nil {
		return 0, 0
	}
	path, err := windows.UTF16PtrFromString(full)
	if err != nil {
		return 0, 0
	}
	var available, total uint64
	if windows.GetDiskFreeSpaceEx(path, &available, &total, nil) != nil || available > total {
		return 0, 0
	}
	return float64(total-available) / (1 << 30), float64(total) / (1 << 30)
}

func readCPUPercent() float64 {
	cpuSample.Lock()
	defer cpuSample.Unlock()
	var idle, kernel, user uint64
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return -1
	}
	// Kernel time includes idle time. Wait for two samples to show interval usage.
	total := kernel + user
	if cpuSample.total == 0 || total < cpuSample.total || idle < cpuSample.idle {
		cpuSample.percent = -1
	} else if total > cpuSample.total {
		delta := total - cpuSample.total
		busy := delta - min(delta, idle-cpuSample.idle)
		cpuSample.percent = 100 * float64(busy) / float64(delta)
	}
	cpuSample.total, cpuSample.idle = total, idle
	return cpuSample.percent
}
