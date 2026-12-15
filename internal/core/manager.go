package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"github.com/openmili/openmili-vpn/internal/tgbot"
)

type Manager struct {
	store          *store.Store
	notifier       *tgbot.Notifier
	singboxBin     string
	clashAPIPort   int
	startedAt      time.Time
	reloadMu       sync.Mutex
	mu             sync.RWMutex
	cmd            *exec.Cmd
	done           chan struct{}
	running        bool
	coreVersion    string
	lastReloadedAt string
	clashToken     string
	applyStatus    string
	logs           []model.CoreLogEntry
	telemetry      []model.TelemetryPoint
	connections    []model.LiveConnection
	binaryFound    bool
	hostCache      model.HostStatus
	hostCacheAt    time.Time
	extIPv4        string
	extIPv6        string
}

func (m *Manager) SetNotifier(n *tgbot.Notifier) {
	m.mu.Lock()
	m.notifier = n
	m.mu.Unlock()
}

func (m *Manager) InvalidateHostCache() {
	m.mu.Lock()
	m.hostCacheAt = time.Time{}
	m.mu.Unlock()
}

// DetectVersion reads the binary's own version without loading panel data.
func DetectVersion(bin string) (string, bool) {
	if _, err := exec.LookPath(bin); err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "version")
	edition.ConfigureCore(cmd)
	cmd.WaitDelay = time.Second
	if out, err := cmd.Output(); err == nil {
		first, _, _ := strings.Cut(string(out), "\n")
		for _, field := range strings.Fields(first) {
			field = strings.TrimPrefix(field, "v")
			if len(field) > 0 && field[0] >= '0' && field[0] <= '9' {
				return field, true
			}
		}
	}
	return "", true
}

func (m *Manager) hasBinary() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.binaryFound
}

func NewManager(st *store.Store, singboxBin string, clashAPIPort int) *Manager {
	if clashAPIPort <= 0 {
		clashAPIPort = 9090
	}
	coreVer, found := DetectVersion(singboxBin)
	now := time.Now()
	pts := make([]model.TelemetryPoint, 0, 12)
	for i := 11; i >= 0; i-- {
		pts = append(pts, model.TelemetryPoint{Time: now.Add(-time.Duration(i*3) * time.Second).Format("15:04:05")})
	}
	return &Manager{
		store: st, singboxBin: singboxBin, clashAPIPort: clashAPIPort, startedAt: now,
		coreVersion: coreVer, binaryFound: found, telemetry: pts,
		logs: []model.CoreLogEntry{{
			ID: "log-init-1", Time: now.Format("15:04:05"), Level: "INFO", Module: "sing-box",
			Message: fmt.Sprintf("control plane supervisor initialized (binary=%s version=%s found=%v)", singboxBin, coreVer, found),
		}},
	}
}

func (m *Manager) Start(ctx context.Context) {
	if err := m.Reload(); err != nil {
		m.AppendLog("ERROR", "sing-box", "initial reload failed: "+err.Error())
	}
	go m.probeExternalIPs(ctx)
	go m.telemetryLoop(ctx)
	go m.schedulerLoop(ctx)
}

func (m *Manager) Stop() {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	m.stopCore()
}

func (m *Manager) stopCore() {
	m.mu.Lock()
	cmd, done := m.cmd, m.done
	m.cmd, m.done, m.running, m.clashToken = nil, nil, false, ""
	m.connections = nil
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (m *Manager) CompileCurrent() ([]byte, error) {
	return m.compileCurrent("")
}

func (m *Manager) AvailableOutboundTags() (map[string]bool, error) {
	types, err := m.RouteOutboundTypes()
	if err != nil {
		return nil, err
	}
	tags := make(map[string]bool, len(types))
	for tag := range types {
		tags[tag] = true
	}
	return tags, nil
}

func (m *Manager) RouteOutboundTypes() (map[string]string, error) {
	obs, outboundsErr := m.store.ListOutbounds()
	warp, warpErr := m.store.GetWarp()
	vg, vpnGateErr := m.store.GetVpnGate()
	aux, auxErr := m.store.GetAuxFreeNodes()
	if err := errors.Join(outboundsErr, warpErr, vpnGateErr, auxErr); err != nil {
		return nil, err
	}
	tags := make(map[string]string)
	for _, ob := range buildOutbounds(CompileParams{Outbounds: obs, Warp: warp, VpnGate: vg, AuxFree: aux}, "prefer_ipv4") {
		tags[ob["tag"].(string)] = ob["type"].(string)
	}
	return tags, nil
}

func (m *Manager) compileCurrent(clashSecret string) ([]byte, error) {
	settings, settingsErr := m.store.GetSettings()
	nodes, nodesErr := m.store.ListNodes()
	subs, subsErr := m.store.ListSubscriptions()
	obs, outboundsErr := m.store.ListOutbounds()
	warp, warpErr := m.store.GetWarp()
	vg, vpnGateErr := m.store.GetVpnGate()
	aux, auxErr := m.store.GetAuxFreeNodes()
	rules, rulesErr := m.store.ListRoutingRules()
	certList, certificatesErr := m.store.ListCertificates()
	dns, dnsErr := m.store.ListDnsUpstreams()
	hosts, hostsErr := m.store.ListHostMappings()
	rss, ruleSetsErr := m.RuleSets()
	if err := errors.Join(settingsErr, nodesErr, subsErr, outboundsErr, warpErr, vpnGateErr,
		auxErr, rulesErr, certificatesErr, dnsErr, hostsErr, ruleSetsErr); err != nil {
		return nil, fmt.Errorf("read core configuration from store: %w", err)
	}
	defCert, defKey, err := m.store.DefaultTLSPaths()
	if err != nil {
		return nil, fmt.Errorf("load default TLS certificate: %w", err)
	}
	up, down, err := m.store.PeriodUsage(settings, time.Now())
	if err != nil {
		return nil, err
	}
	if settings.Protect(up, down) {
		nodes = nil
		subs = nil
		rules = nil
		rss = nil
	}
	return CompileConfig(CompileParams{
		CoreVersion: m.CoreVersion(),
		Nodes:       nodes, Subscriptions: subs, Outbounds: obs, Warp: warp, VpnGate: vg, AuxFree: aux,
		Rules: rules, Settings: settings, Certificates: certList, DnsUpstreams: dns, HostMappings: hosts, RuleSets: rss,
		ClashAPIPort: m.clashAPIPort, ClashSecret: clashSecret, DefaultCertPath: defCert, DefaultKeyPath: defKey,
	})
}

// CheckCurrent validates the current settings without replacing the runtime config.
func (m *Manager) CheckCurrent() (checked bool, err error) {
	compiled, err := m.CompileCurrent()
	if err != nil || !m.hasBinary() {
		return false, err
	}
	candidate, err := m.stageConfig(compiled)
	if err != nil {
		return false, err
	}
	defer os.Remove(candidate)
	return true, m.checkConfig(candidate)
}

func (m *Manager) stageConfig(compiled []byte) (string, error) {
	sbDir := filepath.Join(m.store.DataDir(), "sing-box")
	if err := os.MkdirAll(sbDir, 0o700); err != nil {
		return "", err
	}
	candidate, err := os.CreateTemp(sbDir, "config-*.json.tmp")
	if err != nil {
		return "", err
	}
	_, writeErr := candidate.Write(compiled)
	if err := errors.Join(writeErr, candidate.Close()); err != nil {
		_ = os.Remove(candidate.Name())
		return "", err
	}
	return candidate.Name(), nil
}

func (m *Manager) checkConfig(path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.singboxBin, "check", "-c", path)
	edition.ConfigureCore(cmd)
	cmd.WaitDelay = 2 * time.Second
	if out, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return fmt.Errorf("sing-box check failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) ApplyStatus() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.applyStatus
}

// Retry redetects a core installed since startup without requiring a panel restart.
func (m *Manager) Retry() error {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	if version, ok := DetectVersion(m.singboxBin); ok {
		m.mu.Lock()
		m.binaryFound, m.coreVersion, m.hostCacheAt = true, version, time.Time{}
		m.mu.Unlock()
	}
	return m.reloadLocked()
}

func (m *Manager) Reload() error {
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	return m.reloadLocked()
}
func (m *Manager) reloadLocked() (applyErr error) {
	defer func() {
		if applyErr == nil {
			return
		}
		m.mu.Lock()
		m.applyStatus, m.hostCacheAt = "pending", time.Time{}
		m.mu.Unlock()
		m.AppendLog("ERROR", "sing-box", applyErr.Error())
	}()

	token := inbound.RandomHex(32)
	if !m.binaryFound {
		token = ""
	}
	compiled, err := m.compileCurrent(token)
	if err != nil {
		return m.restoreIfStopped(err)
	}
	candidate, err := m.stageConfig(compiled)
	if err != nil {
		return m.restoreIfStopped(err)
	}
	defer os.Remove(candidate)
	configPath := filepath.Join(filepath.Dir(candidate), "config.json")
	if !m.binaryFound {
		// Preserve the validated runtime configuration across a temporarily missing binary.
		preview := filepath.Join(filepath.Dir(candidate), "config.preview.json")
		if err := os.Rename(candidate, preview); err != nil {
			return err
		}
		m.mu.Lock()
		m.applyStatus, m.hostCacheAt = "dry-run", time.Time{}
		m.mu.Unlock()
		return nil
	}
	if err := m.checkConfig(candidate); err != nil {
		return m.restoreIfStopped(err)
	}
	m.stopCore()
	if err := m.startCore(candidate, token); err != nil {
		return m.restoreIfStopped(fmt.Errorf("start new core: %w", err))
	}
	if err := os.Rename(candidate, configPath); err != nil {
		m.stopCore()
		return m.restoreIfStopped(fmt.Errorf("publish new core configuration: %w", err))
	}
	if hosts, err := m.store.ListHostMappings(); err == nil {
		syncSystemHosts(hosts)
	}
	m.mu.Lock()
	m.applyStatus, m.lastReloadedAt, m.hostCacheAt = "applied", time.Now().Format("15:04:05"), time.Time{}
	m.mu.Unlock()
	m.AppendLog("INFO", "sing-box", "configuration applied")
	return nil
}

// The active path is only replaced after the candidate starts. A failed launch
// can therefore restart the previous file without reconstructing it from the database.
func (m *Manager) restoreIfStopped(cause error) error {
	m.mu.RLock()
	running := m.running
	m.mu.RUnlock()
	if running || !m.binaryFound {
		return cause
	}
	path := filepath.Join(m.store.DataDir(), "sing-box", "config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return cause
	}
	var previous struct {
		Experimental struct {
			Clash struct{ Secret string } `json:"clash_api"`
		}
	}
	if err := json.Unmarshal(raw, &previous); err != nil || previous.Experimental.Clash.Secret == "" {
		return cause
	}
	if err := m.startCore(path, previous.Experimental.Clash.Secret); err != nil {
		return errors.Join(cause, fmt.Errorf("restart previous configuration: %w", err))
	}
	m.AppendLog("WARN", "sing-box", "previous configuration restored")
	return cause
}

func (m *Manager) startCore(path, token string) error {
	cmd := exec.Command(m.singboxBin, "run", "-c", path)
	edition.ConfigureCore(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	m.mu.Lock()
	m.cmd, m.done, m.clashToken = cmd, done, token
	m.mu.Unlock()
	go m.tailLogs(stdout, "INFO")
	go m.tailLogs(stderr, "WARN")
	go func() {
		err := cmd.Wait()
		m.mu.Lock()
		stillCurrent := m.cmd == cmd
		if stillCurrent {
			m.running, m.cmd, m.done, m.clashToken = false, nil, nil, ""
			m.connections = nil
			m.applyStatus, m.hostCacheAt = "pending", time.Time{}
		}
		m.mu.Unlock()
		close(done)
		if stillCurrent && err != nil {
			m.AppendLog("WARN", "sing-box", "core exited: "+err.Error())
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := m.waitForCore(ctx, done); err != nil {
		m.stopCore()
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != cmd {
		return errors.New("core exited before startup completed")
	}
	m.running = true
	return nil
}

func (m *Manager) waitForCore(ctx context.Context, done <-chan struct{}) error {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	consecutive := 0
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for core readiness: %w", ctx.Err())
		case <-done:
			return errors.New("core exited before reporting readiness")
		case <-ticker.C:
			req, err := m.clashRequest(ctx, http.MethodGet, "/version")
			if err != nil {
				return err
			}
			resp, err := clashClient.Do(req)
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					consecutive++
					if consecutive == 2 {
						return nil
					}
					continue
				}
			}
			consecutive = 0
		}
	}
}

func (m *Manager) tailLogs(r io.Reader, level string) {
	if r == nil {
		return
	}
	for sc := bufio.NewScanner(r); sc.Scan(); {
		if line := sc.Text(); line != "" {
			m.AppendLog(level, "sing-box", line)
		}
	}
}

func (m *Manager) AppendLog(level, module, message string) {
	entry := model.CoreLogEntry{ID: "log-" + inbound.RandomHex(4), Time: time.Now().Format("15:04:05"), Level: level, Module: module, Message: message}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.logs) < edition.LogLimit {
		m.logs = append(m.logs, model.CoreLogEntry{})
	}
	copy(m.logs[1:], m.logs)
	m.logs[0] = entry
}

func (m *Manager) ListLogs() []model.CoreLogEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]model.CoreLogEntry{}, m.logs...)
}

func (m *Manager) ClearLogs() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logs = []model.CoreLogEntry{}
}

func (m *Manager) TelemetrySnapshot() []model.TelemetryPoint {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]model.TelemetryPoint(nil), m.telemetry...)
}

func (m *Manager) ListConnections() []model.LiveConnection {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]model.LiveConnection{}, m.connections...)
}

func (m *Manager) CloseConnection(ctx context.Context, id string) error {
	if err := m.closeClashConnections(ctx, "/"+url.PathEscape(id)); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make([]model.LiveConnection, 0, len(m.connections))
	for _, c := range m.connections {
		if c.ID != id {
			next = append(next, c)
		}
	}
	m.connections = next
	return nil
}

func (m *Manager) CloseAllConnections(ctx context.Context) error {
	if err := m.closeClashConnections(ctx, ""); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connections = []model.LiveConnection{}
	return nil
}

var clashClient = &http.Client{
	Timeout:       2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (m *Manager) closeClashConnections(ctx context.Context, suffix string) error {
	m.mu.RLock()
	running := m.running
	m.mu.RUnlock()
	if !running {
		return nil
	}
	req, err := m.clashRequest(ctx, http.MethodDelete, "/connections"+suffix)
	if err != nil {
		return err
	}
	resp, err := clashClient.Do(req)
	if err != nil {
		return fmt.Errorf("close sing-box connections: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("sing-box rejected connection close: HTTP %d", resp.StatusCode)
	}
	return nil
}

func (m *Manager) clashRequest(ctx context.Context, method, path string) (*http.Request, error) {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d%s", m.clashAPIPort, path)
	req, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	token := m.clashToken
	m.mu.RUnlock()
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func (m *Manager) InstalledVersion() (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.coreVersion, m.binaryFound
}

func (m *Manager) CoreVersion() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.coreVersion
}

func (m *Manager) UptimeSeconds() int64 { return int64(time.Since(m.startedAt).Seconds()) }

func counterDelta(total, last int64) int64 {
	if total < last {
		return max(0, total)
	}
	return total - last
}
func (m *Manager) telemetryLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	client := &http.Client{Timeout: 800 * time.Millisecond}
	var prevDown, prevUp int64
	var previousCore *exec.Cmd
	var pending store.UsageBucket
	prevConn := make(map[string][2]int64)
	nodeDelta := make(map[string][2]int64)
	subDelta := make(map[string][2]int64)
	ruleHits := make(map[string]int64)
	flush := func() {
		if len(nodeDelta)+len(subDelta)+len(ruleHits) == 0 && pending.Up == 0 && pending.Down == 0 {
			return
		}
		if err := m.store.RecordTraffic(nodeDelta, subDelta, ruleHits, pending); err != nil {
			m.AppendLog("WARN", "telemetry", "could not flush usage: "+err.Error())
			return
		}
		clear(nodeDelta)
		clear(subDelta)
		clear(ruleHits)
		pending = store.UsageBucket{}
	}
	defer flush()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			var activeCount int
			var conns []model.LiveConnection
			var rxMbps, txMbps float64
			m.mu.RLock()
			running, process := m.running, m.cmd
			m.mu.RUnlock()
			if process != previousCore {
				prevDown, prevUp = 0, 0
				clear(prevConn)
				previousCore = process
			}
			if running {
				req, err := m.clashRequest(ctx, http.MethodGet, "/connections")
				if err == nil {
					if resp, err := client.Do(req); err == nil {
						var res struct {
							DownloadTotal int64 `json:"downloadTotal"`
							UploadTotal   int64 `json:"uploadTotal"`
							Connections   []struct {
								ID       string   `json:"id"`
								Start    string   `json:"start"`
								Upload   int64    `json:"upload"`
								Download int64    `json:"download"`
								Rule     string   `json:"rule"`
								Chains   []string `json:"chains"`
								Metadata struct {
									Network, Type, SourceIP, Host, DestinationIP, DestinationPort, InboundName, InboundPort string
								} `json:"metadata"`
							} `json:"connections"`
						}
						if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&res) == nil {
							pending.Minute = time.Now().Unix() / 60
							pending.Down += counterDelta(res.DownloadTotal, prevDown)
							pending.Up += counterDelta(res.UploadTotal, prevUp)
							if prevDown > 0 && res.DownloadTotal >= prevDown {
								rxMbps = float64(res.DownloadTotal-prevDown) * 8 / (2 * 1_000_000)
							}
							if prevUp > 0 && res.UploadTotal >= prevUp {
								txMbps = float64(res.UploadTotal-prevUp) * 8 / (2 * 1_000_000)
							}
							prevDown, prevUp = res.DownloadTotal, res.UploadTotal
							activeCount = len(res.Connections)
							nodesList, _ := m.store.ListNodes()
							nodeByTag := make(map[string]model.ProxyNode, len(nodesList))
							for _, nd := range nodesList {
								nodeByTag[nd.Tag] = nd
							}
							rules, _ := m.store.ListRoutingRules()
							counters := counterIndex(rules, nodeByTag)
							seenIDs := make(map[string]bool, activeCount)
							ipsPerNode := make(map[string]map[string]bool)
							conns = make([]model.LiveConnection, 0, activeCount)
							now := time.Now()
							for _, cc := range res.Connections {
								seenIDs[cc.ID] = true
								prev, known := prevConn[cc.ID]
								dUp, dDown := max(int64(0), cc.Upload-prev[0]), max(int64(0), cc.Download-prev[1])
								prevConn[cc.ID] = [2]int64{cc.Upload, cc.Download}
								rate := float64(dUp+dDown) * 8 / (2 * 1_000_000)
								dur := 1
								if st, err := time.Parse(time.RFC3339Nano, cc.Start); err == nil {
									dur = max(1, int(now.Sub(st).Seconds()))
								}
								inTag := cc.Metadata.InboundName
								if inTag == "" {
									inTag = cc.Metadata.Type
									if _, tag, found := strings.Cut(inTag, "/"); found {
										inTag = tag
									}
								}
								entry := inTag
								nd, matched := nodeByTag[inTag]
								if matched {
									entry = nd.Remark
									cur := nodeDelta[nd.ID]
									nodeDelta[nd.ID] = [2]int64{cur[0] + dUp, cur[1] + dDown}
									if nd.MaxConcurrentIps > 0 && cc.Metadata.SourceIP != "" {
										if ipsPerNode[nd.ID] == nil {
											ipsPerNode[nd.ID] = make(map[string]bool)
										}
										ipsPerNode[nd.ID][cc.Metadata.SourceIP] = true
										if len(ipsPerNode[nd.ID]) > nd.MaxConcurrentIps {
											if err := m.CloseConnection(ctx, cc.ID); err != nil {
												m.AppendLog("WARN", "limit", err.Error())
											} else {
												m.AppendLog("WARN", "limit", fmt.Sprintf("node %s exceeded maxConcurrentIps (%d): closed %s", nd.Tag, nd.MaxConcurrentIps, cc.Metadata.SourceIP))
												continue
											}
										}
									}
								}
								sid, tag, sig := identity(cc.Rule)
								if !matched {
									sid = ""
								}
								if sid != "" {
									cur := subDelta[sid]
									subDelta[sid] = [2]int64{cur[0] + dUp, cur[1] + dDown}
								}
								if !known && sig != "" && len(cc.Chains) > 0 {
									dest := cc.Chains[len(cc.Chains)-1]
									key := matchKey{"global", "", sig, dest}
									if tag != "" {
										key.scope, key.subject = "node", tag
									} else if sid != "" {
										key.scope, key.subject = "subscription", sid
									}
									id, exists := counters[key]
									if !exists && key.scope == "subscription" {
										id = counters[matchKey{"global", "", sig, dest}]
									}
									if id != "" {
										ruleHits[id]++
									}
								}
								target := cc.Metadata.Host
								if target == "" {
									target = cc.Metadata.DestinationIP
								}
								if cc.Metadata.DestinationPort != "" {
									target += ":" + cc.Metadata.DestinationPort
								}
								ob := "direct"
								if len(cc.Chains) > 0 {
									ob = cc.Chains[0]
								}
								conns = append(conns, model.LiveConnection{
									ID: cc.ID, SourceIP: cc.Metadata.SourceIP, SourceGeo: "Client", EntryLabel: entry, NodeID: nd.ID, SubscriptionID: sid,
									TargetHost: target, Network: cc.Metadata.Network, OutboundTag: ob, RuleMatched: cc.Rule,
									RateMbps: float64(int(rate*10)) / 10, TransferredMB: float64(cc.Download+cc.Upload) / (1024 * 1024), DurationSec: dur,
								})
							}
							for id := range prevConn {
								if !seenIDs[id] {
									delete(prevConn, id)
								}
							}
						}
						_ = resp.Body.Close()
					}
				}
			}
			flush()
			m.mu.Lock()
			// Drop stale connection identities after a failed poll or a concurrent restart.
			if m.running && m.cmd == process {
				m.connections = conns
			} else {
				m.connections = nil
				activeCount = 0
			}
			m.telemetry = append(m.telemetry, model.TelemetryPoint{Time: time.Now().Format("15:04:05"), RxMbps: rxMbps, TxMbps: txMbps, Connections: activeCount})
			if len(m.telemetry) > 36 {
				m.telemetry = m.telemetry[len(m.telemetry)-36:]
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) schedulerLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	lastAlertDay, lastBackupKey := "", ""
	var retry bool
	var previousProtection bool
	if v, e := m.store.GetSettings(); e == nil {
		a, b, _ := m.store.PeriodUsage(v, time.Now())
		previousProtection = v.Protect(a, b)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			settings, err := m.store.GetSettings()
			if err != nil {
				continue
			}
			nodes, err := m.store.ListNodes()
			if err != nil {
				continue
			}
			now, changed := settings.LocalTime(time.Now()), retry
			today := now.Format("2006-01-02")
			totalUp, totalDown, usageErr := m.store.PeriodUsage(settings, now)
			if usageErr != nil {
				m.AppendLog("WARN", "scheduler", usageErr.Error())
				continue
			}
			protected := settings.Protect(totalUp, totalDown)
			if protected != previousProtection {
				changed = true
				previousProtection = protected
				m.store.AppendAuditLog("scheduler", "127.0.0.1", "Monthly quota protection", fmt.Sprint(protected), "ok")
			}
			_, subscriptionsChanged, err := m.store.MutateSubscriptions(nil, func(item *model.Subscription) (bool, error) { return item.Evaluate(settings.BillingMode, now), nil })
			if err != nil {
				m.AppendLog("WARN", "scheduler", err.Error())
			} else if subscriptionsChanged {
				changed = true
				m.store.AppendAuditLog("scheduler", "127.0.0.1", "Subscription quota / renewal", "subscriptions", "ok")
			}
			for i := range nodes {
				candidate := nodes[i]
				if dirty, _ := EvaluateNodeCycle(&candidate, settings.BillingMode, now); !dirty {
					continue
				}
				var msg string
				current, updated, err := m.store.MutateNode(nodes[i].ID, func(node *model.ProxyNode) bool {
					var changed bool
					changed, msg = EvaluateNodeCycle(node, settings.BillingMode, now)
					return changed
				})
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					m.AppendLog("WARN", "scheduler", "could not update node cycle: "+err.Error())
				}
				if updated {
					m.AppendLog("INFO", "scheduler", msg)
					m.store.AppendAuditLog("scheduler", "127.0.0.1", "Cycle Reset / Quota", current.Tag, "ok")
					if m.notifier != nil && settings.TgEvents.NodeCycleReset {
						_ = m.notifier.SendAlert(settings, "Node Cycle Event", msg)
					}
					changed = true
				}
			}
			if changed {
				retry = false
				if err := m.Reload(); err != nil {
					retry = true
					m.AppendLog("WARN", "scheduler", "cycle settings are pending application")
				}
			}
			if m.notifier != nil && lastAlertDay != today {
				if settings.TgEvents.QuotaAlert && settings.MonthlyQuotaGB > 0 {
					billed := BilledTrafficGB(totalUp, totalDown, settings.BillingMode)
					pct := int((billed / settings.MonthlyQuotaGB) * 100)
					if pct >= settings.AlertThresholdPct {
						_ = m.notifier.SendAlert(settings, "VPS Quota Alert", fmt.Sprintf("Monthly traffic reached %d%% (%.1f / %.0f GB)", pct, billed, settings.MonthlyQuotaGB))
						lastAlertDay = today
					}
				}
				if settings.TgEvents.CertExpiry {
					if certList, cErr := m.store.ListCertificates(); cErr == nil {
						for _, c := range certList {
							certs.Refresh(&c, now)
							if c.DaysRemaining <= 14 {
								_ = m.notifier.SendAlert(settings, "TLS Certificate Expiring", fmt.Sprintf("%s expires in %d days (%s)", c.Domain, c.DaysRemaining, c.ExpiresAt))
								lastAlertDay = today
							}
						}
					}
				}
			}
			if settings.AutoBackupEnabled {
				bkKey := today
				if settings.AutoBackupCron == "weekly" {
					y, w := now.ISOWeek()
					bkKey = fmt.Sprintf("%d-W%02d", y, w)
				}
				if bkKey != lastBackupKey {
					if raw, bErr := m.store.ExportBackupJSON(); bErr == nil {
						bkDir := filepath.Join(m.store.DataDir(), "backups")
						_ = os.MkdirAll(bkDir, 0o700)
						fname := "Mili-UI-auto-" + bkKey + ".json"
						if os.WriteFile(filepath.Join(bkDir, fname), raw, 0o600) == nil {
							lastBackupKey = bkKey
							if m.notifier != nil && settings.AutoBackupToTg {
								_ = m.notifier.SendBackupDocument(settings, fname, raw)
							}
						}
					}
				}
			}
		}
	}
}

func syncSystemHosts(mappings []model.HostMapping) {
	if runtime.GOOS != "linux" {
		return
	}
	const beginMark = "# openmili-hosts-begin"
	const endMark = "# openmili-hosts-end"
	raw, err := os.ReadFile("/etc/hosts")
	if err != nil {
		return
	}
	var kept []string
	inBlock, foundBlock := false, false
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		t := strings.TrimSpace(line)
		if t == beginMark {
			inBlock, foundBlock = true, true
			continue
		}
		if t == endMark {
			inBlock = false
			continue
		}
		if !inBlock {
			kept = append(kept, line)
		}
	}
	if len(mappings) == 0 && !foundBlock {
		return
	}
	if len(mappings) > 0 {
		kept = append(kept, beginMark)
		for _, hm := range mappings {
			if d, ip := strings.TrimSpace(hm.Domain), strings.TrimSpace(hm.IP); d != "" && ip != "" {
				kept = append(kept, ip+" "+d)
			}
		}
		kept = append(kept, endMark)
	}
	next := strings.Join(kept, "\n") + "\n"
	if next != string(raw) {
		_ = os.WriteFile("/etc/hosts", []byte(next), 0o644)
	}
}
