package store

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/providers"
	"golang.org/x/crypto/bcrypt"
)

const BackupMaxBytes = 64 << 20
const maxCertificateBytes = 1 << 20

type migrationBackup struct {
	Certificates   []backupCertificate                 `json:"certificates"`
	DefaultTLS     *certificatePair                    `json:"defaultTls,omitempty"`
	VPNGate        storedVpnGatePool                   `json:"vpnGate"`
	AuxFree        []model.AuxiliaryFreeNode           `json:"auxFree"`
	HostUnlocks    []model.HostUnlock                  `json:"hostUnlocks"`
	APIKeys        []backupAPIKey                      `json:"apiKeys"`
	AuditLogs      []model.AuditLogEntry               `json:"auditLogs"`
	ProviderOrders []model.ProviderOrder               `json:"providerOrders"`
	Provisioned    []model.ProvisionedResidentialProxy `json:"provisionedProxies"`
	Webhooks       []model.PartnerWebhookEvent         `json:"webhookEvents"`
	PasswordHash   string                              `json:"adminPasswordHash"`
}

type backupAPIKey struct {
	model.AdminApiKey
	SecretHash string `json:"secretHash"`
}

type backupCertificate struct {
	Metadata model.ManagedCertificate `json:"metadata"`
	Pair     certificatePair          `json:"pair"`
}

type certificatePair struct {
	Certificate string `json:"certificatePem"`
	Key         string `json:"privateKeyPem"`
}

type certPaths struct {
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

func readBackupKV[T any](tx *sql.Tx, key string) (T, error) {
	return getJSONRow[T](tx, `SELECT payload FROM kv_state WHERE key=?`, key)
}

func (s *Store) DefaultTLSPaths() (string, string, error) {
	paths, err := kvGet[certPaths](s, "restored_default_tls")
	if errors.Is(err, sql.ErrNoRows) {
		return certs.EnsureDefaultSelfSigned(s.dataDir)
	}
	return paths.Cert, paths.Key, err
}

func (s *Store) collectBackup(tx *sql.Tx) (BackupPayload, error) {
	var p BackupPayload
	var problems []error
	var err error
	p.History, err = listJSONRows[UsageBucket](tx, `SELECT json_object('minute',minute,'up',up_bytes,'down',down_bytes) FROM traffic_history ORDER BY minute`)
	problems = append(problems, err)
	p.Settings, err = readBackupKV[model.PanelSettings](tx, "settings")
	problems = append(problems, err)
	p.Nodes, err = listJSONRows[model.ProxyNode](tx, `SELECT payload FROM nodes ORDER BY sort_order,id`)
	problems = append(problems, err)
	p.Subscriptions, err = listJSONRows[model.Subscription](tx, `SELECT payload FROM subscriptions ORDER BY sort_order,id`)
	problems = append(problems, err)
	p.Rules, err = listJSONRows[model.RoutingRule](tx, `SELECT payload FROM routing_rules ORDER BY priority,id`)
	problems = append(problems, err)
	p.Outbounds, err = listJSONRows[model.OutboundItem](tx, `SELECT payload FROM outbounds ORDER BY sort_order,id`)
	problems = append(problems, err)
	p.DnsUpstreams, err = listJSONRows[model.DnsUpstream](tx, `SELECT payload FROM dns_upstreams ORDER BY sort_order,id`)
	problems = append(problems, err)
	p.HostMappings, err = listJSONRows[model.HostMapping](tx, `SELECT payload FROM host_mappings ORDER BY id`)
	problems = append(problems, err)
	p.RuleSets, err = listJSONRows[model.RuleSetItem](tx, `SELECT payload FROM rule_sets ORDER BY sort_order,id`)
	problems = append(problems, err)
	warp, err := readBackupKV[storedWarp](tx, "warp")
	problems = append(problems, err)
	reserved := append([]int{}, warp.Reserved...)
	p.Warp = &backupWarp{WarpConfig: warp.WarpConfig, PrivateKey: &warp.PrivateKey, Reserved: &reserved}
	p.Migration = &migrationBackup{}
	m := p.Migration
	m.VPNGate, err = readBackupKV[storedVpnGatePool](tx, "vpngate")
	problems = append(problems, err)
	for i := range m.VPNGate.Nodes {
		m.VPNGate.Nodes[i].BridgePort = nil
	}
	m.AuxFree, err = readBackupKV[[]model.AuxiliaryFreeNode](tx, "aux_free")
	problems = append(problems, err)
	m.HostUnlocks, err = readBackupKV[[]model.HostUnlock](tx, "host_unlocks")
	problems = append(problems, err)
	m.APIKeys, err = listJSONRows[backupAPIKey](tx, `SELECT json_set(payload,'$.secretHash',secret_hash) FROM api_keys ORDER BY id`)
	problems = append(problems, err)
	m.AuditLogs, err = listJSONRows[model.AuditLogEntry](tx, `SELECT payload FROM audit_logs ORDER BY created_at,id`)
	problems = append(problems, err)
	m.ProviderOrders, err = listJSONRows[model.ProviderOrder](tx, `SELECT payload FROM provider_orders ORDER BY rowid`)
	problems = append(problems, err)
	m.Provisioned, err = listJSONRows[model.ProvisionedResidentialProxy](tx, `SELECT payload FROM provisioned_proxies ORDER BY id`)
	problems = append(problems, err)
	m.Webhooks, err = listJSONRows[model.PartnerWebhookEvent](tx, `SELECT payload FROM webhook_events ORDER BY occurred_at,id`)
	problems = append(problems, err)
	err = tx.QueryRow(`SELECT value FROM meta WHERE key = 'admin_password_hash'`).Scan(&m.PasswordHash)
	problems = append(problems, err)
	records, err := listJSONRows[model.ManagedCertificate](tx, `SELECT payload FROM certificates ORDER BY id`)
	problems = append(problems, err)
	if err := errors.Join(problems...); err != nil {
		return p, err
	}

	m.Certificates = make([]backupCertificate, 0, len(records))
	for _, record := range records {
		pair, err := s.readCertificatePair(certPaths{record.CertPath, record.KeyPath})
		if err != nil {
			return p, fmt.Errorf("read certificate %q: %w", record.ID, err)
		}
		record.CertPath, record.KeyPath = "", ""
		m.Certificates = append(m.Certificates, backupCertificate{Metadata: record, Pair: pair})
	}
	defaultPaths, err := readBackupKV[certPaths](tx, "restored_default_tls")
	if errors.Is(err, ErrNotFound) {
		dir := filepath.Join(s.dataDir, "certs", "_auto")
		defaultPaths = certPaths{filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")}
		_, certErr := os.Stat(defaultPaths.Cert)
		_, keyErr := os.Stat(defaultPaths.Key)
		if errors.Is(certErr, os.ErrNotExist) && errors.Is(keyErr, os.ErrNotExist) {
			return p, nil
		}
		if err := errors.Join(certErr, keyErr); err != nil {
			return p, err
		}
	} else if err != nil {
		return p, err
	}
	pair, err := s.readCertificatePair(defaultPaths)
	if err != nil {
		return p, err
	}
	m.DefaultTLS = &pair
	return p, nil
}

func (s *Store) readCertificatePair(paths certPaths) (certificatePair, error) {
	base, err := filepath.Abs(filepath.Join(s.dataDir, "certs"))
	if err != nil {
		return certificatePair{}, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return certificatePair{}, err
	}
	defer root.Close()
	read := func(path string) (string, error) {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		relative, err := filepath.Rel(base, absolute)
		if err != nil {
			return "", err
		}
		file, err := root.Open(relative)
		if err != nil {
			return "", err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			return "", errors.New("certificate is not a regular file")
		}
		data, err := io.ReadAll(io.LimitReader(file, maxCertificateBytes+1))
		if len(data) > maxCertificateBytes {
			return "", errors.New("certificate file is too large")
		}
		return string(data), err
	}
	cert, err := read(paths.Cert)
	if err != nil {
		return certificatePair{}, err
	}
	key, err := read(paths.Key)
	if err != nil {
		return certificatePair{}, err
	}
	if _, err := tls.X509KeyPair([]byte(cert), []byte(key)); err != nil {
		return certificatePair{}, err
	}
	return certificatePair{cert, key}, nil
}

func (s *Store) stageBackupCertificates(m *migrationBackup) ([]model.ManagedCertificate, *certPaths, func(), error) {
	if len(m.Certificates) == 0 && m.DefaultTLS == nil {
		return nil, nil, func() {}, nil
	}
	base := filepath.Join(s.dataDir, "certs")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, nil, nil, err
	}
	dir, err := os.MkdirTemp(base, "restore-")
	if err != nil {
		return nil, nil, nil, err
	}
	var staged []string
	cleanup := func() {
		for _, path := range staged {
			_ = os.Remove(path)
		}
		_ = os.Remove(dir)
	}
	save := func(index int, pair certificatePair) (certPaths, error) {
		if len(pair.Certificate) > maxCertificateBytes || len(pair.Key) > maxCertificateBytes {
			return certPaths{}, errors.New("certificate file is too large")
		}
		if _, err := tls.X509KeyPair([]byte(pair.Certificate), []byte(pair.Key)); err != nil {
			return certPaths{}, err
		}
		paths := certPaths{filepath.Join(dir, fmt.Sprintf("cert-%d.pem", index)), filepath.Join(dir, fmt.Sprintf("key-%d.pem", index))}
		staged = append(staged, paths.Cert, paths.Key)
		if err := os.WriteFile(paths.Cert, []byte(pair.Certificate), 0o600); err != nil {
			return certPaths{}, err
		}
		return paths, os.WriteFile(paths.Key, []byte(pair.Key), 0o600)
	}
	var records []model.ManagedCertificate
	for i, item := range m.Certificates {
		if item.Metadata.ID == "" || item.Metadata.Domain == "" {
			cleanup()
			return nil, nil, nil, errors.New("invalid certificate metadata")
		}
		paths, err := save(i, item.Pair)
		if err != nil {
			cleanup()
			return nil, nil, nil, err
		}
		record := item.Metadata
		record.CertPath, record.KeyPath = paths.Cert, paths.Key
		records = append(records, record)
	}
	var defaultPaths *certPaths
	if m.DefaultTLS != nil {
		paths, err := save(len(m.Certificates), *m.DefaultTLS)
		if err != nil {
			cleanup()
			return nil, nil, nil, err
		}
		defaultPaths = &paths
	}
	return records, defaultPaths, cleanup, nil
}

func restoreMigration(tx *sql.Tx, m *migrationBackup, records []model.ManagedCertificate, defaults *certPaths, saveKV func(string, any) error) error {
	for _, table := range []string{"certificates", "api_keys", "audit_logs", "provider_orders", "provisioned_proxies", "webhook_events"} {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
			return err
		}
	}
	for _, cert := range records {
		if _, err := tx.Exec(`INSERT INTO certificates(id,domain,payload) VALUES(?,?,?)`, cert.ID, cert.Domain, string(mustMarshal(cert))); err != nil {
			return err
		}
	}
	if defaults != nil {
		if err := saveKV("restored_default_tls", defaults); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`DELETE FROM kv_state WHERE key='restored_default_tls'`); err != nil {
		return err
	}
	for i := range m.VPNGate.Nodes {
		m.VPNGate.Nodes[i].BridgePort = nil
	}
	for key, value := range map[string]any{"vpngate": m.VPNGate, "aux_free": m.AuxFree, "host_unlocks": m.HostUnlocks} {
		if err := saveKV(key, value); err != nil {
			return err
		}
	}
	for _, key := range m.APIKeys {
		hash, err := hex.DecodeString(key.SecretHash)
		if err != nil || len(hash) != 32 || (key.Scope != "read" && key.Scope != "read-write") {
			return errors.New("invalid API key metadata in backup")
		}
		if _, err := tx.Exec(`INSERT INTO api_keys(id,secret_hash,payload) VALUES(?,?,?)`, key.ID, key.SecretHash, string(mustMarshal(key.AdminApiKey))); err != nil {
			return err
		}
	}
	for _, log := range m.AuditLogs {
		if _, err := tx.Exec(`INSERT INTO audit_logs(id,created_at,payload) VALUES(?,?,?)`, log.ID, log.Time, string(mustMarshal(log))); err != nil {
			return err
		}
	}
	for _, order := range m.ProviderOrders {
		if order.Status == "pending" && !providers.ValidCheckoutURL(order.CheckoutURL) {
			return errors.New("invalid provider checkout in backup")
		}
		if _, err := tx.Exec(`INSERT INTO provider_orders(id,payload) VALUES(?,?)`, order.ID, string(mustMarshal(order))); err != nil {
			return err
		}
	}
	for _, proxy := range m.Provisioned {
		if _, err := tx.Exec(`INSERT INTO provisioned_proxies(id,payload) VALUES(?,?)`, proxy.ID, string(mustMarshal(proxy))); err != nil {
			return err
		}
	}
	for _, event := range m.Webhooks {
		if fresh, err := insertProviderEvent(tx, event); err != nil || !fresh {
			return errors.Join(err, errors.New("could not restore provider event"))
		}
	}
	if _, err := bcrypt.Cost([]byte(m.PasswordHash)); err != nil {
		return errors.New("invalid administrator password hash")
	}
	if _, err := tx.Exec(`UPDATE meta SET value=? WHERE key='admin_password_hash'`, m.PasswordHash); err != nil {
		return err
	}
	return bumpJWTVersion(tx)
}

func (s *Store) snapshotBackup() (BackupPayload, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tx, err := s.db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return BackupPayload{}, err
	}
	defer tx.Rollback()
	backup, err := s.collectBackup(tx)
	if err != nil {
		return backup, err
	}
	return backup, tx.Commit()
}
