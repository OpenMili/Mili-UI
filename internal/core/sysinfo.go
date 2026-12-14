package core

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func (m *Manager) probeExternalIPs() {
	cl := &http.Client{Timeout: 2500 * time.Millisecond}
	fetch := func(endpoint string) string {
		resp, err := cl.Get(endpoint)
		if err != nil {
			return ""
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		for _, line := range strings.Split(string(body), "\n") {
			if strings.HasPrefix(line, "ip=") {
				ip := strings.TrimSpace(strings.TrimPrefix(line, "ip="))
				if parsed := net.ParseIP(ip); parsed != nil {
					return parsed.String()
				}
			}
		}
		return ""
	}
	v4 := fetch("https://1.1.1.1/cdn-cgi/trace")
	v6 := fetch("https://[2606:4700:4700::1111]/cdn-cgi/trace")
	if v4 != "" || v6 != "" {
		m.mu.Lock()
		if v4 != "" && net.ParseIP(v4).To4() != nil {
			m.extIPv4 = v4
		}
		if v6 != "" && net.ParseIP(v6).To4() == nil {
			m.extIPv6 = v6
		}
		m.hostCacheAt = time.Time{}
		m.mu.Unlock()
	}
}

func (m *Manager) CollectHostStatus() model.HostStatus {
	m.mu.RLock()
	if !m.hostCacheAt.IsZero() && time.Since(m.hostCacheAt) < 1500*time.Millisecond {
		cached := m.hostCache
		m.mu.RUnlock()
		return cached
	}
	extV4, extV6 := m.extIPv4, m.extIPv6
	m.mu.RUnlock()

	settings, _ := m.store.GetSettings()
	unlocks, err := m.store.GetHostUnlocks()
	if err != nil {
		unlocks = []model.HostUnlock{}
	}
	periodNow := time.Now()

	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "openmili-node"
	}

	v4, v6 := LocalAddresses()
	if p := net.ParseIP(v4); (v4 == "" || p == nil || p.IsPrivate() || p.IsLoopback()) && extV4 != "" {
		v4 = extV4
	}
	if v4 == "" {
		v4 = "127.0.0.1"
	}
	if v6 == "" && extV6 != "" {
		v6 = extV6
	}
	if customV6 := strings.Trim(strings.TrimSpace(settings.CustomShareHostV6), "[]"); customV6 != "" {
		v6 = customV6
	}

	totalUp, totalDown, _ := m.store.PeriodUsage(settings, periodNow)

	memUsedMB, memTotalMB, uptimeText := readHostMemAndUptime(m.UptimeSeconds())
	diskUsedGB, diskTotalGB := readDiskStats(m.store.DataDir())

	m.mu.RLock()
	activeConns := len(m.connections)
	coreVer := m.coreVersion
	coreRunning := m.running
	coreApplyStatus := m.applyStatus
	coreBinFound := m.binaryFound
	lastReloaded := m.lastReloadedAt
	m.mu.RUnlock()

	_, dockerEnvErr := os.Stat("/.dockerenv")
	inContainer := dockerEnvErr == nil || os.Getenv("container") != ""
	parsedV4 := net.ParseIP(v4)
	ipv4IsPrivate := parsedV4 == nil || parsedV4.IsPrivate() || parsedV4.IsLoopback()

	st := model.HostStatus{
		Hostname:      hostname,
		PublicIPv4:    v4,
		PublicIPv6:    v6,
		IPv6Available: v6 != "" && settings.IPv6Enabled,
		IPv6Subnet:    settings.IPv6SubnetCidr,
		OS:            runtime.GOOS + "/" + runtime.GOARCH,
		Kernel:        settings.BbrMode,
		CoreName:      "sing-box",
		CoreVersion:   coreVer,
		UptimeText:    uptimeText,
		CPUPercent:    readCPUPercent(),
		MemUsedMB:     memUsedMB,
		MemTotalMB:    memTotalMB,
		DiskUsedGB:    diskUsedGB,
		DiskTotalGB:   diskTotalGB,
		MeterSince:    m.store.MeterSince(), PeriodStart: settings.PeriodStart(periodNow), QuotaPaused: settings.Protect(totalUp, totalDown),
		UsedUpMonthGB:     totalUp,
		UsedDownMonthGB:   totalDown,
		ActiveConnections: activeConns,
		HostUnlocks:       unlocks,
		CoreRunning:       coreRunning,
		CoreApplyStatus:   coreApplyStatus,
		CoreBinaryFound:   coreBinFound,
		InContainer:       inContainer,
		IPv4IsPrivate:     ipv4IsPrivate,
		LastReloadedAt:    lastReloaded,
	}
	m.mu.Lock()
	m.hostCache, m.hostCacheAt = st, time.Now()
	m.mu.Unlock()
	return st
}

// LocalAddresses prefers a public interface and falls back to a private IPv4 address.
func LocalAddresses() (ipv4, ipv6 string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "", ""
	}
	var privateV4 string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			var ip net.IP
			switch v := a.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
				continue
			}
			if v4 := ip.To4(); v4 != nil {
				if !v4.IsPrivate() && ipv4 == "" {
					ipv4 = v4.String()
				} else if privateV4 == "" {
					privateV4 = v4.String()
				}
			} else if ip.IsGlobalUnicast() && ipv6 == "" {
				ipv6 = ip.String()
			}
		}
	}
	if ipv4 == "" {
		ipv4 = privateV4
	}
	return ipv4, ipv6
}

func formatDurationShort(sec int64) string {
	d := time.Duration(sec) * time.Second
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd %dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", max(1, mins))
}
