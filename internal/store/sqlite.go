package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/model"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("record not found")

type Store struct {
	db      *sql.DB
	dataDir string
	mu      sync.RWMutex
}

func Open(dataDir string) (*Store, string, error) {
	s, err := openDatabase(dataDir, "openmili.db")
	if err != nil {
		return nil, "", err
	}
	if err := s.migrate(); err != nil {
		_ = s.Close()
		return nil, "", err
	}
	if err := s.migrateRouteOrder(); err != nil {
		_ = s.Close()
		return nil, "", err
	}
	pwd, err := s.ensureSeeded()
	if err != nil {
		_ = s.Close()
		return nil, "", err
	}
	return s, pwd, nil
}

func OpenPartnerLedger(dataDir string) (*Store, error) {
	s, err := openDatabase(dataDir, "partner-ledger.db")
	if err != nil {
		return nil, err
	}
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS webhook_events (id TEXT PRIMARY KEY, occurred_at TEXT NOT NULL, payload TEXT NOT NULL)`); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

func openDatabase(dataDir, file string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dataDir, file)
	created, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		if err := created.Close(); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	pragmas := []string{"PRAGMA busy_timeout=5000;", "PRAGMA journal_mode=WAL;", "PRAGMA foreign_keys=ON;", "PRAGMA synchronous=NORMAL;"}
	if edition.Lite {
		pragmas = append(pragmas, "PRAGMA cache_size=-512;", "PRAGMA mmap_size=0;", "PRAGMA wal_autocheckpoint=128;")
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("sqlite pragma %s: %w", p, err)
		}
	}
	return &Store{db: db, dataDir: dataDir}, nil
}

func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) DataDir() string { return s.dataDir }

func (s *Store) migrate() error {
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS traffic_history (minute INTEGER PRIMARY KEY, up_bytes INTEGER NOT NULL, down_bytes INTEGER NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS kv_state (key TEXT PRIMARY KEY, payload TEXT NOT NULL, updated_at TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS nodes (id TEXT PRIMARY KEY, sort_order INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS subscriptions (id TEXT PRIMARY KEY, sort_order INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS outbounds (id TEXT PRIMARY KEY, sort_order INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS routing_rules (id TEXT PRIMARY KEY, priority INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS certificates (id TEXT PRIMARY KEY, domain TEXT NOT NULL, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS dns_upstreams (id TEXT PRIMARY KEY, sort_order INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS host_mappings (id TEXT PRIMARY KEY, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS rule_sets (id TEXT PRIMARY KEY, sort_order INTEGER NOT NULL DEFAULT 0, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS provisioned_proxies (id TEXT PRIMARY KEY, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS provider_orders (id TEXT PRIMARY KEY, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS webhook_events (id TEXT PRIMARY KEY, occurred_at TEXT NOT NULL, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS api_keys (id TEXT PRIMARY KEY, secret_hash TEXT NOT NULL UNIQUE, payload TEXT NOT NULL);`,
		`CREATE TABLE IF NOT EXISTS audit_logs (id TEXT PRIMARY KEY, created_at TEXT NOT NULL, payload TEXT NOT NULL);`,
	}
	for _, stmt := range ddl {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`INSERT OR IGNORE INTO meta(key,value) VALUES('meter_since',?)`, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) MeterSince() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, _ := s.getMeta("meter_since")
	return v
}
func (s *Store) getMeta(key string) (string, error) {
	var val string
	return val, s.db.QueryRow(`SELECT value FROM meta WHERE key = ?`, key).Scan(&val)
}

func (s *Store) setMeta(key, val string) error {
	_, err := s.db.Exec(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, val)
	return err
}

func (s *Store) JWTSecret() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	hexStr, err := s.getMeta("jwt_secret")
	if err != nil {
		return nil, err
	}
	return hex.DecodeString(hexStr)
}

func (s *Store) JWTVersion() (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return readJWTVersion(s.db)
}

func readJWTVersion(db interface{ QueryRow(string, ...any) *sql.Row }) (int, error) {
	var raw string
	err := db.QueryRow(`SELECT value FROM meta WHERE key = 'jwt_version'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil // Legacy databases start at version 1.
	}
	if err != nil {
		return 0, err
	}
	version, err := strconv.Atoi(raw)
	if err != nil || version < 1 {
		return 0, errors.New("invalid session version")
	}
	return version, nil
}

func (s *Store) RevokeSessions(version int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := readJWTVersion(tx)
	if err != nil || current != version {
		return err
	}
	if err := writeNextJWTVersion(tx, current); err != nil {
		return err
	}
	return tx.Commit()
}

func writeNextJWTVersion(tx *sql.Tx, version int) error {
	_, err := tx.Exec(`INSERT INTO meta(key, value) VALUES('jwt_version', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.Itoa(version+1))
	return err
}

func (s *Store) VerifyAdminLogin(username, password string) bool {
	settings, err := s.GetSettings()
	if err != nil || username != settings.AdminUsername {
		return false
	}
	hash, err := s.getMeta("admin_password_hash")
	return err == nil && auth.VerifyPassword(hash, password)
}

func (s *Store) SetAdminPassword(newPassword string) error {
	if newPassword == "" {
		return errors.New("admin password cannot be empty")
	}
	return s.saveAdminSettings(nil, newPassword)
}

// SaveSettingsWithPassword commits the settings, optional password and session
// revocation together. A rejected settings write must leave credentials intact.
func (s *Store) SaveSettingsWithPassword(next model.PanelSettings, newPassword string) error {
	return s.saveAdminSettings(&next, newPassword)
}

func (s *Store) saveAdminSettings(next *model.PanelSettings, newPassword string) error {
	var hash string
	if newPassword != "" {
		var err error
		hash, err = auth.HashPassword(newPassword)
		if err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	revoke := hash != ""
	if next != nil {
		authChanged, err := writeSettingsTx(tx, *next)
		if err != nil {
			return err
		}
		revoke = revoke || authChanged
	}
	if hash != "" {
		if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES('admin_password_hash', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, hash); err != nil {
			return err
		}
	}
	if revoke {
		if err := bumpJWTVersion(tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func writeSettingsTx(tx *sql.Tx, next model.PanelSettings) (authChanged bool, err error) {
	var raw string
	if err := tx.QueryRow(`SELECT payload FROM kv_state WHERE key = 'settings'`).Scan(&raw); err != nil {
		return false, err
	}
	var current model.PanelSettings
	if err := json.Unmarshal([]byte(raw), &current); err != nil {
		return false, err
	}
	updated, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(`UPDATE kv_state SET payload = ?, updated_at = ? WHERE key = 'settings'`, string(updated), time.Now().UTC().Format(time.RFC3339)); err != nil {
		return false, err
	}
	return current.AdminUsername != next.AdminUsername || current.TwoFactorEnabled != next.TwoFactorEnabled ||
		current.TwoFactorSecret != next.TwoFactorSecret, nil
}

func bumpJWTVersion(tx *sql.Tx) error {
	version, err := readJWTVersion(tx)
	if err != nil {
		return err
	}
	return writeNextJWTVersion(tx, version)
}

func (s *Store) ResetAdminCredentials() (string, error) {
	raw := auth.RandomAdminPassword()
	return raw, s.SetAdminPassword(raw)
}

func randomBytesHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) saveKV(key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO kv_state(key, payload, updated_at) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at`,
		key, string(raw), time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

func (s *Store) loadKV(key string, dst any) error {
	var raw string
	if err := s.db.QueryRow(`SELECT payload FROM kv_state WHERE key = ?`, key).Scan(&raw); err != nil {
		return err
	}
	return json.Unmarshal([]byte(raw), dst)
}
