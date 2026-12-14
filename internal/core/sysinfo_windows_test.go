package core

import (
	"testing"
	"time"
)

func TestWindowsDashboardResources(t *testing.T) {
	used, total, uptime := readHostMemAndUptime(0)
	if total <= 0 || used < 0 || used > total || uptime == "" {
		t.Fatal("invalid memory or uptime")
	}
	disk, capacity := readDiskStats(t.TempDir())
	if capacity <= 0 || disk < 0 || disk > capacity {
		t.Fatal("invalid disk usage")
	}
	readCPUPercent()
	time.Sleep(100 * time.Millisecond)
	if cpu := readCPUPercent(); cpu < 0 || cpu > 100 {
		t.Errorf("invalid CPU usage: %v", cpu)
	}
}
