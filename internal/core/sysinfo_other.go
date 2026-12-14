//go:build !linux && !windows

package core

func readHostMemAndUptime(panelUptimeSec int64) (int64, int64, string) {
	return 0, 0, formatDurationShort(panelUptimeSec)
}

func readDiskStats(string) (float64, float64) { return 0, 0 }
func readCPUPercent() float64                 { return -1 }
