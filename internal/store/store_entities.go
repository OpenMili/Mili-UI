package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/model"
)

func kvGet[T any](s *Store, key string) (T, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out T
	return out, s.loadKV(key, &out)
}

func (s *Store) kvSet(key string, v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveKV(key, v)
}

func listTable[T any](s *Store, q string, args ...any) ([]T, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return listJSONRows[T](s.db, q, args...)
}

func getByID[T any](s *Store, table, id string) (T, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return getJSONRow[T](s.db, `SELECT payload FROM `+table+` WHERE id = ?`, id)
}

func (s *Store) saveOrdered(table, id string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	update := "excluded.payload"
	if table == "nodes" || table == "subscriptions" {
		update = `json_set(excluded.payload,
			'$.usedUpGB', COALESCE(json_extract(` + table + `.payload, '$.usedUpGB'), 0),
			'$.usedDownGB', COALESCE(json_extract(` + table + `.payload, '$.usedDownGB'), 0))`
	}
	_, err = s.db.Exec(`INSERT INTO `+table+`(id,sort_order,payload)
		VALUES(?, (SELECT COALESCE(MAX(sort_order),0)+1 FROM `+table+`), ?)
		ON CONFLICT(id) DO UPDATE SET payload=`+update, id, string(raw))
	return err
}

func (s *Store) savePlain(table, id string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO `+table+`(id, payload) VALUES(?, ?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload`,
		id, string(raw),
	)
	return err
}

func (s *Store) delByID(table, id string, checkNotFound bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Exec(`DELETE FROM `+table+` WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if checkNotFound {
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
	}
	return nil
}

func (s *Store) GetSettings() (model.PanelSettings, error) {
	return kvGet[model.PanelSettings](s, "settings")
}
func (s *Store) SaveSettings(v model.PanelSettings) error { return s.SaveSettingsWithPassword(v, "") }

type storedWarp struct {
	model.WarpConfig
	PrivateKey string `json:"privateKey,omitempty"`
	Reserved   []int  `json:"reserved,omitempty"`
}

type storedVpnGateNode struct {
	model.VpnGateNode
	OvpnConfig string `json:"ovpnConfig,omitempty"`
}

type storedVpnGatePool struct {
	Enabled       bool                `json:"enabled"`
	Fetched       bool                `json:"fetched"`
	IsolationMode string              `json:"isolationMode"`
	AutoFailover  bool                `json:"autoFailover"`
	LastSyncedAt  *string             `json:"lastSyncedAt"`
	Nodes         []storedVpnGateNode `json:"nodes"`
}

func (s *Store) GetWarp() (model.WarpConfig, error) {
	w, err := kvGet[storedWarp](s, "warp")
	if err != nil {
		return model.WarpConfig{}, err
	}
	out := w.WarpConfig
	if out.ProbedAt == "" {
		out.LatencyMs = nil
	}
	out.PrivateKey, out.Reserved = w.PrivateKey, w.Reserved
	return out, nil
}
func (s *Store) SaveWarp(v model.WarpConfig) error {
	return s.kvSet("warp", storedWarp{WarpConfig: v, PrivateKey: v.PrivateKey, Reserved: v.Reserved})
}
func (s *Store) GetVpnGate() (model.VpnGatePoolConfig, error) {
	p, err := kvGet[storedVpnGatePool](s, "vpngate")
	if err != nil {
		return model.VpnGatePoolConfig{}, err
	}
	nodes := make([]model.VpnGateNode, len(p.Nodes))
	for i, n := range p.Nodes {
		nodes[i] = n.VpnGateNode
		nodes[i].OvpnConfig = n.OvpnConfig
	}
	return model.VpnGatePoolConfig{
		Enabled: p.Enabled, Fetched: p.Fetched, IsolationMode: p.IsolationMode,
		AutoFailover: p.AutoFailover, LastSyncedAt: p.LastSyncedAt, Nodes: nodes,
	}, nil
}
func (s *Store) SaveVpnGate(v model.VpnGatePoolConfig) error {
	nodes := make([]storedVpnGateNode, len(v.Nodes))
	for i, n := range v.Nodes {
		nodes[i] = storedVpnGateNode{VpnGateNode: n, OvpnConfig: n.OvpnConfig}
	}
	return s.kvSet("vpngate", storedVpnGatePool{
		Enabled: v.Enabled, Fetched: v.Fetched, IsolationMode: v.IsolationMode,
		AutoFailover: v.AutoFailover, LastSyncedAt: v.LastSyncedAt, Nodes: nodes,
	})
}
func (s *Store) GetAuxFreeNodes() ([]model.AuxiliaryFreeNode, error) {
	return kvGet[[]model.AuxiliaryFreeNode](s, "aux_free")
}
func (s *Store) SaveAuxFreeNodes(v []model.AuxiliaryFreeNode) error { return s.kvSet("aux_free", v) }
func (s *Store) GetHostUnlocks() ([]model.HostUnlock, error) {
	return kvGet[[]model.HostUnlock](s, "host_unlocks")
}
func (s *Store) SaveHostUnlocks(v []model.HostUnlock) error { return s.kvSet("host_unlocks", v) }

func (s *Store) ListNodes() ([]model.ProxyNode, error) {
	return listTable[model.ProxyNode](s, `SELECT payload FROM nodes ORDER BY sort_order ASC, id ASC`)
}
func (s *Store) GetNode(id string) (model.ProxyNode, error) {
	return getByID[model.ProxyNode](s, "nodes", id)
}
func (s *Store) SaveNode(n model.ProxyNode) error { return s.saveOrdered("nodes", n.ID, n) }
func (s *Store) DeleteNode(id string) error       { return s.delByID("nodes", id, true) }

func (s *Store) ListSubscriptions() ([]model.Subscription, error) {
	return listTable[model.Subscription](s, `SELECT payload FROM subscriptions ORDER BY sort_order ASC, id ASC`)
}
func (s *Store) GetSubscription(id string) (model.Subscription, error) {
	return getByID[model.Subscription](s, "subscriptions", id)
}
func (s *Store) SaveSubscription(v model.Subscription) error {
	return s.saveOrdered("subscriptions", v.ID, v)
}

func (s *Store) FindSubscriptionByToken(token string) (model.Subscription, error) {
	subs, err := s.ListSubscriptions()
	if err != nil {
		return model.Subscription{}, err
	}
	for _, sub := range subs {
		if sub.Token == token {
			return sub, nil
		}
	}
	return model.Subscription{}, ErrNotFound
}

func (s *Store) InsertOutbounds(items []model.OutboundItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, e := s.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var ix int
	if e := tx.QueryRow(`SELECT coalesce(max(sort_order),0) FROM outbounds`).Scan(&ix); e != nil {
		return e
	}
	for _, item := range items {
		ix++
		r, e := tx.Exec(`INSERT INTO outbounds(id,sort_order,payload) SELECT ?,?,? WHERE NOT EXISTS(SELECT 1 FROM outbounds WHERE json_extract(payload,'$.tag')=?)`, item.ID, ix, string(mustMarshal(item)), item.Tag)
		if e != nil {
			return e
		}
		if n, e := r.RowsAffected(); e != nil || n != 1 {
			return fmt.Errorf("duplicate outbound tag")
		}
	}
	return tx.Commit()
}
func (s *Store) ListOutbounds() ([]model.OutboundItem, error) {
	list, err := listTable[model.OutboundItem](s, `SELECT payload FROM outbounds ORDER BY sort_order ASC, id ASC`)
	for i := range list {
		if list[i].ProbedAt == "" && list[i].Kind != "block" {
			list[i].LatencyMs = nil
			if list[i].Status == "online" || list[i].Status == "degraded" {
				list[i].Status = "unknown"
			}
		}
	}
	return list, err
}
func (s *Store) SaveOutbound(ob model.OutboundItem) error {
	return s.saveOrdered("outbounds", ob.ID, ob)
}

// A late probe must not recreate a deleted outbound or overwrite an edited server.
func (s *Store) UpdateProbe(ob model.OutboundItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`UPDATE outbounds SET payload=json_set(payload,'$.latencyMs',?,'$.status',?,'$.probedAt',?) WHERE id=? AND json_extract(payload,'$.tag')=? AND json_extract(payload,'$.server')=? AND json_extract(payload,'$.kind')=?`, ob.LatencyMs, ob.Status, ob.ProbedAt, ob.ID, ob.Tag, ob.Server, ob.Kind)
	return err
}
func (s *Store) DeleteOutbound(id string) error { return s.delByID("outbounds", id, true) }

func (s *Store) ListRoutingRules() ([]model.RoutingRule, error) {
	return listTable[model.RoutingRule](s, `SELECT payload FROM routing_rules ORDER BY priority ASC, id ASC`)
}
func (s *Store) DeleteRoutingRule(id string) error { return s.delByID("routing_rules", id, false) }

func (s *Store) SaveRoutingRule(r model.RoutingRule) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO routing_rules(id, priority, payload) VALUES(?, ?, ?) ON CONFLICT(id) DO UPDATE SET priority=excluded.priority,
			payload=json_set(excluded.payload,'$.hitCount',COALESCE(json_extract(routing_rules.payload,'$.hitCount'),0))`,
		r.ID, r.Priority, string(raw),
	)
	return err
}

func (s *Store) SaveRuleTargetBindings(tier, entityID string, selectedIDs []string) error {
	selected := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selected[id] = true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rules, err := listJSONRows[model.RoutingRule](tx, `SELECT payload FROM routing_rules WHERE json_extract(payload,'$.tier') = ?`, tier)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		targets := make([]string, 0, len(rule.TargetIds)+1)
		hadTarget := false
		for _, id := range rule.TargetIds {
			if id == entityID {
				hadTarget = true
			} else {
				targets = append(targets, id)
			}
		}
		if hadTarget == selected[rule.ID] {
			continue
		}
		if selected[rule.ID] {
			targets = append(targets, entityID)
		}
		raw, err := json.Marshal(targets)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE routing_rules SET payload=json_set(payload,'$.targetIds',json(?)) WHERE id=?`, string(raw), rule.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SaveRoutingPriorities(rules []model.RoutingRule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, rule := range rules {
		if _, err := tx.Exec(`UPDATE routing_rules SET priority=?, payload=json_set(payload,'$.priority',?,'$.afterDefaults',?) WHERE id=?`, rule.Priority, rule.Priority, rule.AfterDefaults, rule.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ListCertificates() ([]model.ManagedCertificate, error) {
	return listTable[model.ManagedCertificate](s, `SELECT payload FROM certificates ORDER BY id ASC`)
}
func (s *Store) GetCertificate(id string) (model.ManagedCertificate, error) {
	return getByID[model.ManagedCertificate](s, "certificates", id)
}
func (s *Store) DeleteCertificate(id string) error { return s.delByID("certificates", id, false) }

func (s *Store) SaveCertificate(c model.ManagedCertificate) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.Exec(
		`INSERT INTO certificates(id, domain, payload) VALUES(?, ?, ?) ON CONFLICT(id) DO UPDATE SET domain=excluded.domain, payload=excluded.payload`,
		c.ID, c.Domain, string(raw),
	)
	return err
}

func (s *Store) ListDnsUpstreams() ([]model.DnsUpstream, error) {
	return listTable[model.DnsUpstream](s, `SELECT payload FROM dns_upstreams ORDER BY sort_order ASC, id ASC`)
}
func (s *Store) SaveDnsUpstream(d model.DnsUpstream) error {
	return s.saveOrdered("dns_upstreams", d.ID, d)
}
func (s *Store) DeleteDnsUpstream(id string) error { return s.delByID("dns_upstreams", id, false) }

func (s *Store) ListHostMappings() ([]model.HostMapping, error) {
	return listTable[model.HostMapping](s, `SELECT payload FROM host_mappings ORDER BY id ASC`)
}
func (s *Store) SaveHostMapping(h model.HostMapping) error {
	return s.savePlain("host_mappings", h.ID, h)
}
func (s *Store) DeleteHostMapping(id string) error { return s.delByID("host_mappings", id, false) }

func (s *Store) ReplaceRuleSets(old, next []model.RuleSetItem) error {
	if len(old) != len(next) {
		return fmt.Errorf("rule set mismatch")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for i, rs := range next {
		current, err := getJSONRow[model.RuleSetItem](tx, `SELECT payload FROM rule_sets WHERE id=?`, rs.ID)
		if err != nil {
			return err
		}
		if current.Digest != old[i].Digest || current.URL != old[i].URL || current.Tag != old[i].Tag || current.Format != old[i].Format || current.Enabled != old[i].Enabled {
			return fmt.Errorf("rule sets changed, retry")
		}
		if _, err := tx.Exec(`UPDATE rule_sets SET payload=? WHERE id=?`, string(mustMarshal(rs)), rs.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (s *Store) ListRuleSets() ([]model.RuleSetItem, error) {
	return listTable[model.RuleSetItem](s, `SELECT payload FROM rule_sets ORDER BY sort_order ASC, id ASC`)
}
func (s *Store) SaveRuleSet(rs model.RuleSetItem) error { return s.saveOrdered("rule_sets", rs.ID, rs) }
func (s *Store) DeleteRuleSet(id string) error          { return s.delByID("rule_sets", id, false) }

func (s *Store) ListProvisionedProxies() ([]model.ProvisionedResidentialProxy, error) {
	return listTable[model.ProvisionedResidentialProxy](s, `SELECT payload FROM provisioned_proxies ORDER BY id ASC`)
}

func (s *Store) ListWebhookEvents() ([]model.PartnerWebhookEvent, error) {
	return listTable[model.PartnerWebhookEvent](s, `SELECT payload FROM webhook_events ORDER BY occurred_at DESC, id DESC LIMIT 100`)
}

func (s *Store) ListApiKeys() ([]model.AdminApiKey, error) {
	return listTable[model.AdminApiKey](s, `SELECT payload FROM api_keys ORDER BY id DESC`)
}
func (s *Store) DeleteApiKey(id string) error { return s.delByID("api_keys", id, false) }

func (s *Store) CreateApiKey(name, scope string) (model.AdminApiKey, string, error) {
	return s.CreateExpiringKey(name, scope, "")
}
func (s *Store) CreateExpiringKey(name, scope, expires string) (model.AdminApiKey, string, error) {
	rawSecret := fmt.Sprintf("om_ak_%s_%s", scope[:min(2, len(scope))], auth.RandomHex(16))
	key := model.AdminApiKey{ExpiresAt: expires,
		ID:         "ak-" + auth.RandomHex(4),
		Name:       name,
		Prefix:     rawSecret[:min(14, len(rawSecret))] + "••••",
		Scope:      scope,
		LastUsedAt: "never",
		CreatedAt:  time.Now().UTC().Format("2006-01-02"),
	}
	payload, err := json.Marshal(key)
	if err != nil {
		return key, "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`INSERT INTO api_keys(id, secret_hash, payload) VALUES(?, ?, ?)`, key.ID, auth.HashApiKey(rawSecret), string(payload)); err != nil {
		return key, "", err
	}
	return key, rawSecret, nil
}

func (s *Store) VerifyApiKey(rawSecret string) (model.AdminApiKey, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var payload string
	if err := s.db.QueryRow(`SELECT payload FROM api_keys WHERE secret_hash = ?`, auth.HashApiKey(rawSecret)).Scan(&payload); err != nil {
		return model.AdminApiKey{}, false
	}
	var key model.AdminApiKey
	if err := json.Unmarshal([]byte(payload), &key); err != nil {
		return model.AdminApiKey{}, false
	}
	if key.Disabled {
		return model.AdminApiKey{}, false
	}
	if key.ExpiresAt != "" {
		end, e := time.Parse(time.RFC3339, key.ExpiresAt)
		if e != nil || !time.Now().Before(end) {
			return model.AdminApiKey{}, false
		}
	}
	key.LastUsedAt = time.Now().Format("2006-01-02 15:04")
	if updated, err := json.Marshal(key); err == nil {
		_, _ = s.db.Exec(`UPDATE api_keys SET payload = ? WHERE id = ?`, string(updated), key.ID)
	}
	return key, true
}

func (s *Store) SetKeyDisabled(id string, disabled bool) (model.AdminApiKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, err := getJSONRow[model.AdminApiKey](s.db, `SELECT payload FROM api_keys WHERE id=?`, id)
	if err != nil {
		return key, err
	}
	key.Disabled = disabled
	_, err = s.db.Exec(`UPDATE api_keys SET payload=? WHERE id=?`, string(mustMarshal(key)), id)
	return key, err
}

func (s *Store) AppendAuditLog(actor, ip, action, target, result string) {
	entry := model.AuditLogEntry{
		ID: "aud-" + auth.RandomHex(4), Time: time.Now().Format("2006-01-02 15:04:05"),
		Actor: actor, IP: ip, Action: action, Target: target, Result: result,
	}
	if raw, err := json.Marshal(entry); err == nil {
		s.mu.Lock()
		_, _ = s.db.Exec(`INSERT INTO audit_logs(id, created_at, payload) VALUES(?, ?, ?)`, entry.ID, entry.Time, string(raw))
		s.mu.Unlock()
	}
}

func (s *Store) ListAuditLogs() ([]model.AuditLogEntry, error) {
	return listTable[model.AuditLogEntry](s, `SELECT payload FROM audit_logs ORDER BY created_at DESC LIMIT 200`)
}

func (s *Store) ClearAuditLogs() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM audit_logs`)
	return err
}

func listJSONRows[T any](db interface {
	Query(string, ...any) (*sql.Rows, error)
}, query string, args ...any) ([]T, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var item T
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func getJSONRow[T any](db interface{ QueryRow(string, ...any) *sql.Row }, query string, args ...any) (T, error) {
	var item T
	var raw string
	err := db.QueryRow(query, args...).Scan(&raw)
	if err == sql.ErrNoRows {
		return item, ErrNotFound
	}
	if err != nil {
		return item, err
	}
	return item, json.Unmarshal([]byte(raw), &item)
}
