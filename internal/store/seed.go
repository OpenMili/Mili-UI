package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
)

type BackupPayload struct {
	RouteOrder    string               `json:"routeOrder,omitempty"`
	History       []UsageBucket        `json:"trafficHistory"`
	Version       string               `json:"version"`
	ExportedAt    string               `json:"exportedAt"`
	Settings      model.PanelSettings  `json:"settings"`
	Nodes         []model.ProxyNode    `json:"nodes"`
	Subscriptions []model.Subscription `json:"subscriptions"`
	Rules         []model.RoutingRule  `json:"rules"`
	Outbounds     []model.OutboundItem `json:"outbounds"`
	Warp          *backupWarp          `json:"warp"`
	DnsUpstreams  []model.DnsUpstream  `json:"dnsUpstreams"`
	HostMappings  []model.HostMapping  `json:"hostMappings"`
	RuleSets      []model.RuleSetItem  `json:"ruleSets"`
	Migration     *migrationBackup     `json:"migration,omitempty"`
}

// WARP secrets are excluded from the public WarpConfig JSON. Keep them only in
// the persisted state and the administrator backup format.
type backupWarp struct {
	model.WarpConfig
	PrivateKey *string `json:"privateKey,omitempty"`
	Reserved   *[]int  `json:"reserved,omitempty"`
}

func (s *Store) ensureSeeded() (string, error) {
	var initialized string
	err := s.db.QueryRow(`SELECT value FROM meta WHERE key = 'initialized'`).Scan(&initialized)
	if err == nil && initialized == "1" {
		return "", nil
	}
	if err != nil && err != sql.ErrNoRows {
		return "", err
	}

	if err := s.setMeta("jwt_secret", randomBytesHex(32)); err != nil {
		return "", err
	}
	initialPassword := auth.RandomAdminPassword()
	hash, err := auth.HashPassword(initialPassword)
	if err != nil {
		return "", err
	}
	if err := s.setMeta("admin_password_hash", hash); err != nil {
		return "", err
	}

	settings := model.PanelSettings{
		BillingMode: "unidirectional", MonthlyQuotaGB: 4000, BillingResetDay: 1,
		VpsPrice: 24, VpsCurrency: "CNY", VpsBillingCycle: "monthly",
		VpsExpiresAt:      time.Now().AddDate(0, 6, 0).Format("2006-01-02"),
		AlertThresholdPct: 85, AutoSuspendOnQuota: true, Timezone: "Asia/Shanghai", Language: "zh-CN",
		IPv6Enabled: true, DefaultListenMode: "dual", DefaultShareAddress: "ipv4",
		IPv6SubnetCidr: "2001:db8::/64", DnsStrategy: "prefer_ipv4", BbrMode: "bbr2",
		SniffEnabled: true, AutoFirewallSync: true, FirewallBackend: "ufw",
		AdminUsername: "admin", WebPath: "/openmili", ListenPort: 8080,
		TwoFactorSecret: auth.RandomBase32Secret(15), Fail2banThreshold: 5, Fail2banBanMinutes: 30,
		LogLevel: "warn", GeoAutoUpdateCron: "0 4 * * *",
		AutoBackupCron: "daily", PrivateMeshToken: "om_mesh_live_" + auth.RandomHex(8),
	}
	if err := s.saveKV("settings", settings); err != nil {
		return "", err
	}
	if err := s.saveKV("warp", model.WarpConfig{
		Mode: "wireguard", Tier: "free", EndpointStack: "ipv4", Endpoint: "162.159.193.10:2408",
		AssignedIPv4: "172.16.0.2", AssignedIPv6: "2606:4700:d0::a29f:c10a", ExitRegion: "Cloudflare WARP",
	}); err != nil {
		return "", err
	}
	if err := s.saveKV("vpngate", model.VpnGatePoolConfig{
		IsolationMode: "userspace-netstack", AutoFailover: true, Nodes: []model.VpnGateNode{},
	}); err != nil {
		return "", err
	}
	if err := s.saveKV("aux_free", []model.AuxiliaryFreeNode{
		{ID: "psiphon", Name: "Psiphon", ProtocolLabel: "OSSH / SOCKS5", ExitCountry: "Japan", CountryCode: "JP", LocalSocksAddr: "127.0.0.1:19210", AvailableCountries: []model.CountryOption{{Label: "Japan", Code: "JP"}, {Label: "Singapore", Code: "SG"}, {Label: "United States", Code: "US"}, {Label: "Germany", Code: "DE"}, {Label: "United Kingdom", Code: "GB"}}},
		{ID: "tor", Name: "Tor Onion", ProtocolLabel: "sing-box tor", ExitCountry: "Germany", CountryCode: "DE", LocalSocksAddr: "127.0.0.1:19220", AvailableCountries: []model.CountryOption{{Label: "Germany", Code: "DE"}, {Label: "Netherlands", Code: "NL"}, {Label: "Switzerland", Code: "CH"}}},
		{ID: "riseup", Name: "RiseupVPN", ProtocolLabel: "OpenVPN", ExitCountry: "Netherlands", CountryCode: "NL", LocalSocksAddr: "127.0.0.1:19230", AvailableCountries: []model.CountryOption{{Label: "Netherlands", Code: "NL"}, {Label: "Canada", Code: "CA"}, {Label: "France", Code: "FR"}}},
	}); err != nil {
		return "", err
	}

	_ = s.saveKV("host_unlocks", []model.HostUnlock{})
	_ = s.SaveOutbound(model.OutboundItem{ID: "ob-direct", Tag: "direct", Name: "Direct (Local)", Kind: "direct", Server: "local", Region: "Host", CountryCode: "SG", Status: "unknown", Source: "system"})
	_ = s.SaveOutbound(model.OutboundItem{ID: "ob-block", Tag: "block", Name: "Block", Kind: "block", Server: "0.0.0.0", Region: "Sink", CountryCode: "XX", Status: "online", Source: "system"})

	defaultNode := model.ProxyNode{
		ID: "node-1", Tag: "vless-443", Remark: "Default-REALITY", Protocol: "vless-reality",
		IPStack: "dual", Port: 443, Enabled: true, OutboundTag: "direct",
		CyclePolicy: model.CycleResetPolicy{IntervalDays: 30, ResetTrafficOnCycle: true, CurrentCycle: 1},
	}
	if err := inbound.FillNodeDefaults(&defaultNode, "127.0.0.1", map[int]bool{}); err == nil {
		_ = s.SaveNode(defaultNode)
	}
	if err := s.SaveRoutingRule(defaultRoute()); err != nil {
		return "", err
	}
	_ = s.SaveDnsUpstream(model.DnsUpstream{ID: "dns-cf", Tag: "dns-cloudflare", Address: "https://1.1.1.1/dns-query", Detour: "direct", Strategy: "prefer_ipv4", Enabled: true})
	_ = s.SaveDnsUpstream(model.DnsUpstream{ID: "dns-cf-v6", Tag: "dns-cf-ipv6", Address: "https://[2606:4700:4700::1111]/dns-query", Detour: "direct", Strategy: "ipv6_only", Enabled: false})

	_ = s.SaveRuleSet(model.RuleSetItem{ID: "rs-ads", Tag: "geosite-category-ads-all", Format: "binary", URL: "https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-category-ads-all.srs", Enabled: true})
	_ = s.SaveRuleSet(model.RuleSetItem{ID: "rs-cn-ip", Tag: "geoip-cn", Format: "binary", URL: "https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs", Enabled: true})

	s.AppendAuditLog("system", "127.0.0.1", "Panel Initialized", "SQLite Schema v1", "ok")
	if err := s.setMeta("initialized", "1"); err != nil {
		return "", err
	}
	return initialPassword, nil
}

func (s *Store) ExportBackupJSON() ([]byte, error) {
	backup, err := s.snapshotBackup()
	if err != nil {
		return nil, fmt.Errorf("read migration backup: %w", err)
	}
	backup.RouteOrder = orderedRoutes
	backup.Version, backup.ExportedAt = "3.6.0", time.Now().UTC().Format(time.RFC3339)
	raw, err := json.MarshalIndent(backup, "", "  ")
	if len(raw) > BackupMaxBytes {
		return nil, errors.New("migration backup exceeds the size limit")
	}
	return raw, err
}

func (s *Store) ImportBackupJSON(raw []byte) error {
	if len(raw) > BackupMaxBytes {
		return errors.New("migration backup exceeds the size limit")
	}
	var p BackupPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if err := model.ValidateSubscriptionTemplates(p.Settings.SubscriptionTemplates); err != nil {
		return err
	}
	if p.Settings.AdminUsername == "" && len(p.Nodes) == 0 {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var records []model.ManagedCertificate
	var defaults *certPaths
	var cleanup func()
	var committed bool
	if p.Migration != nil {
		var err error
		records, defaults, cleanup, err = s.stageBackupCertificates(p.Migration)
		if err != nil {
			return fmt.Errorf("stage backup certificates: %w", err)
		}
		defer func() {
			if !committed {
				cleanup()
			}
		}()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC().Format(time.RFC3339)
	saveKVTx := func(k string, v any) error {
		b, mErr := json.Marshal(v)
		if mErr != nil {
			return mErr
		}
		_, e := tx.Exec(`INSERT INTO kv_state(key, payload, updated_at) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at`, k, string(b), now)
		return e
	}
	replaceOrderedTx := func(table string, ids []string, payloads [][]byte) error {
		if _, e := tx.Exec(`DELETE FROM ` + table); e != nil {
			return e
		}
		for i, id := range ids {
			if _, e := tx.Exec(`INSERT INTO `+table+`(id, sort_order, payload) VALUES(?, ?, ?)`, id, i+1, string(payloads[i])); e != nil {
				return e
			}
		}
		return nil
	}
	if p.Settings.AdminUsername != "" {
		authChanged, err := writeSettingsTx(tx, p.Settings)
		if err != nil {
			return err
		}
		if authChanged {
			if err := bumpJWTVersion(tx); err != nil {
				return err
			}
		}
	}
	if p.History != nil {
		if _, err := tx.Exec(`DELETE FROM traffic_history`); err != nil {
			return err
		}
		for _, b := range p.History {
			if b.Up < 0 || b.Down < 0 || b.Minute < 0 {
				return errors.New("invalid history bucket")
			}
			if _, err := tx.Exec(`INSERT INTO traffic_history VALUES(?,?,?)`, b.Minute, b.Up, b.Down); err != nil {
				return err
			}
		}
	}
	if p.Nodes != nil {
		ids, pls := make([]string, len(p.Nodes)), make([][]byte, len(p.Nodes))
		for i, it := range p.Nodes {
			ids[i], pls[i] = it.ID, mustMarshal(it)
		}
		if err := replaceOrderedTx("nodes", ids, pls); err != nil {
			return err
		}
	}
	if p.Subscriptions != nil {
		ids, pls := make([]string, len(p.Subscriptions)), make([][]byte, len(p.Subscriptions))
		for i, it := range p.Subscriptions {
			ids[i], pls[i] = it.ID, mustMarshal(it)
		}
		if err := replaceOrderedTx("subscriptions", ids, pls); err != nil {
			return err
		}
	}
	if p.Rules != nil {
		if p.RouteOrder == "" {
			if err := convertLegacyOrder(tx, p.Rules); err != nil {
				return err
			}
		} else if p.RouteOrder != orderedRoutes {
			return errors.New("unknown routing order format")
		}
		if _, err := tx.Exec(`DELETE FROM routing_rules`); err != nil {
			return err
		}
		for _, r := range p.Rules {
			if _, err := tx.Exec(`INSERT INTO routing_rules(id, priority, payload) VALUES(?, ?, ?)`, r.ID, r.Priority, string(mustMarshal(r))); err != nil {
				return err
			}
		}
	}
	if p.Outbounds != nil {
		obs := append([]model.OutboundItem(nil), p.Outbounds...)
		hasDirect, hasBlock := false, false
		for _, o := range obs {
			if o.Tag == "direct" {
				hasDirect = true
			} else if o.Tag == "block" {
				hasBlock = true
			}
		}
		if !hasDirect {
			obs = append([]model.OutboundItem{{ID: "ob-direct", Tag: "direct", Name: "Direct (Local)", Kind: "direct", Server: "local", Region: "Host", CountryCode: "SG", Status: "unknown", Source: "system"}}, obs...)
		}
		if !hasBlock {
			obs = append(obs, model.OutboundItem{ID: "ob-block", Tag: "block", Name: "Block", Kind: "block", Server: "0.0.0.0", Region: "Sink", CountryCode: "XX", Status: "online", Source: "system"})
		}
		ids, pls := make([]string, len(obs)), make([][]byte, len(obs))
		for i, it := range obs {
			ids[i], pls[i] = it.ID, mustMarshal(it)
		}
		if err := replaceOrderedTx("outbounds", ids, pls); err != nil {
			return err
		}
	}
	if p.DnsUpstreams != nil {
		ids, pls := make([]string, len(p.DnsUpstreams)), make([][]byte, len(p.DnsUpstreams))
		for i, it := range p.DnsUpstreams {
			ids[i], pls[i] = it.ID, mustMarshal(it)
		}
		if err := replaceOrderedTx("dns_upstreams", ids, pls); err != nil {
			return err
		}
	}
	if p.HostMappings != nil {
		if _, err := tx.Exec(`DELETE FROM host_mappings`); err != nil {
			return err
		}
		for _, hm := range p.HostMappings {
			if _, err := tx.Exec(`INSERT INTO host_mappings(id, payload) VALUES(?, ?)`, hm.ID, string(mustMarshal(hm))); err != nil {
				return err
			}
		}
	}
	if p.RuleSets != nil {
		ids, pls := make([]string, len(p.RuleSets)), make([][]byte, len(p.RuleSets))
		for i, it := range p.RuleSets {
			ids[i], pls[i] = it.ID, mustMarshal(it)
		}
		if err := replaceOrderedTx("rule_sets", ids, pls); err != nil {
			return err
		}
	}
	if p.Warp != nil && p.Warp.Endpoint != "" {
		warp := storedWarp{WarpConfig: p.Warp.WarpConfig}
		if p.Warp.PrivateKey == nil || p.Warp.Reserved == nil {
			// Legacy snapshots omitted WARP credentials. Retain local credentials
			// for the same assigned addresses when updating an existing install.
			var raw string
			if err := tx.QueryRow(`SELECT payload FROM kv_state WHERE key = 'warp'`).Scan(&raw); err != nil {
				return err
			}
			var existing storedWarp
			if err := json.Unmarshal([]byte(raw), &existing); err != nil {
				return err
			}
			if warp.AssignedIPv4 == existing.AssignedIPv4 && warp.AssignedIPv6 == existing.AssignedIPv6 {
				warp.PrivateKey, warp.Reserved = existing.PrivateKey, existing.Reserved
			}
		}
		if p.Warp.PrivateKey != nil {
			warp.PrivateKey = *p.Warp.PrivateKey
		}
		if p.Warp.Reserved != nil {
			warp.Reserved = *p.Warp.Reserved
		}
		if warp.Enabled && warp.PrivateKey == "" {
			return errors.New("backup is missing the private key for enabled WARP")
		}
		if err := saveKVTx("warp", warp); err != nil {
			return err
		}
	}
	if p.Migration != nil {
		if err := restoreMigration(tx, p.Migration, records, defaults, saveKVTx); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	return nil
}

func mustMarshal(v any) []byte { b, _ := json.Marshal(v); return b }
