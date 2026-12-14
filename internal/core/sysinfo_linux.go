//go:build linux

package core

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

func readHostMemAndUptime(panelUptimeSec int64) (usedMB, totalMB int64, uptimeText string) {
	if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
		var totalKB int64
		availKB := int64(-1)
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			v, _ := strconv.ParseInt(fields[1], 10, 64)
			if fields[0] == "MemTotal:" {
				totalKB = v
			} else if fields[0] == "MemAvailable:" {
				availKB = v
			}
		}
		if totalKB > 0 && availKB >= 0 && availKB <= totalKB {
			totalMB = totalKB / 1024
			usedMB = (totalKB - availKB) / 1024
		}
	}

	uptimeSec := panelUptimeSec
	if raw, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
				uptimeSec = int64(f)
			}
		}
	}
	return usedMB, totalMB, formatDurationShort(uptimeSec)
}

func readDiskStats(dir string) (usedGB, totalGB float64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	free := float64(st.Bavail) * float64(st.Bsize)
	const gb = 1024 * 1024 * 1024
	return (total - free) / gb, total / gb
}

var (
	cpuMu      sync.Mutex
	prevTotal  uint64
	prevIdle   uint64
	lastCPUPct float64
)

func readCPUPercent() float64 {
	if raw, err := os.ReadFile("/proc/stat"); err == nil {
		first := strings.SplitN(string(raw), "\n", 2)[0]
		fields := strings.Fields(first)
		if len(fields) >= 5 && fields[0] == "cpu" {
			var total, idle uint64
			for i := 1; i < len(fields); i++ {
				v, _ := strconv.ParseUint(fields[i], 10, 64)
				total += v
				if i == 4 || i == 5 {
					idle += v
				}
			}
			cpuMu.Lock()
			if prevTotal > 0 && total > prevTotal {
				dt, di := total-prevTotal, idle-prevIdle
				if di <= dt {
					lastCPUPct = float64(dt-di) / float64(dt) * 100
				}
			} else if prevTotal == 0 {
				lastCPUPct = -1
			}
			prevTotal, prevIdle = total, idle
			pct := lastCPUPct
			cpuMu.Unlock()
			return pct
		}
	}
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(raw))
		if len(fields) > 0 {
			if load1, err := strconv.ParseFloat(fields[0], 64); err == nil {
				cpus := float64(max(1, runtime.NumCPU()))
				pct := min(100.0, (load1/cpus)*100)
				return float64(int(pct*10)) / 10
			}
		}
	}
	return -1
}
