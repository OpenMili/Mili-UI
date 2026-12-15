package config

import (
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Release builds inject the exact release tag with -ldflags. Untagged binaries
// cannot be reliably ordered against a published release.
var Version = "dev"

type Config struct {
	InitPanel           bool           `yaml:"-"`
	SetupAuto           bool           `yaml:"-"`
	SetHost             string         `yaml:"-"`
	SetupHost           string         `yaml:"-"`
	SetupPort           string         `yaml:"-"`
	SetupPath           string         `yaml:"-"`
	SetupLang           string         `yaml:"-"`
	UpdateRepo          string         `yaml:"update_repo"`
	ReleaseBase         string         `yaml:"release_base"`
	CheckUpdates        bool           `yaml:"-"`
	CachedUpdates       bool           `yaml:"-"`
	ResolveSingBox      string         `yaml:"-"`
	ListSingBox         bool           `yaml:"-"`
	ShowCoreTarget      bool           `yaml:"-"`
	CompareRelease      string         `yaml:"-"`
	ConfigFile          string         `yaml:"-"`
	Listen              string         `yaml:"listen"`
	ListenExplicit      bool           `yaml:"-"`
	TLSListen           string         `yaml:"tls_listen"`
	DataDir             string         `yaml:"data_dir"`
	SingBoxBin          string         `yaml:"singbox_bin"`
	ClashAPIPort        int            `yaml:"clash_api_port"`
	PartnerHubURL       string         `yaml:"partner_hub_url"`
	PartnerID           string         `yaml:"partner_id"`
	PartnerSecret       string         `yaml:"partner_secret"`
	TrustedProxies      []netip.Prefix `yaml:"trusted_proxies"`
	DevNoAuth           bool           `yaml:"dev_no_auth"`
	ResetAdmin          bool           `yaml:"-"`
	ShowEdition         bool           `yaml:"-"`
	ShowVersion         bool           `yaml:"-"`
	ShowInfo            bool           `yaml:"-"`
	SetAdmin            string         `yaml:"-"`
	SetPort             int            `yaml:"-"`
	SetPath             string         `yaml:"-"`
	Disable2FA          bool           `yaml:"-"`
	ClearWhitelist      bool           `yaml:"-"`
	BackupFile          string         `yaml:"-"`
	RestoreFile         string         `yaml:"-"`
	CheckCore           bool           `yaml:"-"`
	SetAdminStdin       string         `yaml:"-"`
	VerifyAdminPassword bool           `yaml:"-"`
	CheckPort           int            `yaml:"-"`
	IssuePanelCert      string         `yaml:"-"`
	ACMEWebroot         string         `yaml:"-"`
	HTTPSPort           int            `yaml:"-"`
	RegisterInstall     string         `yaml:"-"`
	RemoveInstall       string         `yaml:"-"`
	UninstallWait       bool           `yaml:"-"`
}

func DefaultConfig() Config {
	return Config{
		Listen:       ":8080",
		DataDir:      "./data",
		SingBoxBin:   "sing-box",
		ClashAPIPort: 9090,
		PartnerID:    "openmili_official",
		DevNoAuth:    false,
	}
}

func Load(args []string) (Config, error) {
	cfg := DefaultConfig()

	fs := flag.NewFlagSet("openmili-panel", flag.ContinueOnError)
	cfgFile := fs.String("config", envOr("OPENMILI_CONFIG", ""), "Path to YAML configuration file")
	listen := fs.String("listen", "", "HTTP listen address (e.g. :8080 or 127.0.0.1:8080)")
	tlsListen := fs.String("tls-listen", "", "Optional HTTPS listen address using bound PanelCertID (e.g. :8443)")
	dataDir := fs.String("data-dir", "", "Directory for SQLite database, certs, and sing-box configs")
	sbBin := fs.String("singbox-bin", "", "Path to sing-box binary")
	clashPort := fs.Int("clash-port", 0, "Local Clash API port for sing-box telemetry")
	partnerURL := fs.String("partner-hub", "", "Mili-UI Partner Hub base URL")
	devNoAuth := fs.Bool("dev-no-auth", false, "Disable authentication gate (local development only)")
	resetAdmin := fs.Bool("reset-admin", false, "Reset admin credentials to a freshly generated random password")
	fs.BoolVar(&cfg.CheckUpdates, "check-updates", false, "Query stable panel and sing-box releases without installing them")
	fs.BoolVar(&cfg.CachedUpdates, "cached-updates", false, "Read cached update status without using the network")
	fs.BoolVar(&cfg.ListSingBox, "list-singbox", false, "List recent stable sing-box releases for this architecture")
	fs.BoolVar(&cfg.ShowCoreTarget, "core-update-target", false, "Print the saved sing-box release preference")
	fs.StringVar(&cfg.ResolveSingBox, "resolve-singbox", "", "Resolve the Linux archive version and SHA-256 for latest or an explicit version")
	fs.StringVar(&cfg.CompareRelease, "compare-release", "", "Compare installed,candidate semantic versions")
	fs.BoolVar(&cfg.InitPanel, "init-panel", false, "Set up a new installation without overwriting existing accounts")
	fs.BoolVar(&cfg.SetupAuto, "setup-auto", false, "Use generated defaults without prompting")
	fs.StringVar(&cfg.SetHost, "set-host", "", "Set the login URL host, or auto for detection")
	fs.StringVar(&cfg.SetupHost, "setup-host", "", "Host or IP used in the login URL")
	fs.StringVar(&cfg.SetupPort, "setup-port", "", "HTTP port for a fresh installation")
	fs.StringVar(&cfg.SetupPath, "setup-path", "", "Login path for a fresh installation")
	fs.StringVar(&cfg.SetupLang, "setup-lang", "", "Installation language")
	showEdition := fs.Bool("edition", false, "Print full or lite and exit")
	showVer := fs.Bool("version", false, "Print version and exit")
	showInfo := fs.Bool("show-info", false, "Print panel configuration summary and exit")
	setAdmin := fs.String("set-admin", "", "Set admin credentials as username:password")
	setPort := fs.Int("set-port", 0, "Update panel listen port in database")
	setPath := fs.String("set-path", "", "Update panel web path in database")
	disable2FA := fs.Bool("disable-2fa", false, "Disable 2FA TOTP in database")
	clearWl := fs.Bool("clear-whitelist", false, "Clear admin login IP whitelist in database")
	backupFile := fs.String("backup", "", "Export JSON backup to file path")
	restoreFile := fs.String("restore", "", "Import JSON backup from file path")
	setAdminStdin := fs.String("set-admin-stdin", "", "Set the administrator and read the password from stdin; an empty line generates a password")
	verifyPassword := fs.Bool("verify-admin-password", false, "Verify the current administrator password from stdin")
	checkPort := fs.Int("check-port", 0, "Check whether a local TCP port can be bound")
	issuePanelCert := fs.String("issue-panel-cert", "", "Issue a public HTTPS certificate for the panel's DNS hostname")
	acmeWebroot := fs.String("acme-webroot", envOr("OPENMILI_ACME_WEBROOT", ""), "Existing website root for HTTP-01 validation on port 80")
	httpsPort := fs.Int("https-port", 0, "Panel HTTPS port (default 8443)")
	registerInstall := fs.String("register-install", "", "Record a systemd, openrc, or standalone managed installation")
	removeInstall := fs.String("remove-managed-install", "", "Remove the managed installation (keep or purge data)")
	uninstallWait := fs.Bool("uninstall-wait", false, "Allow a queued uninstall request to finish before stopping the panel")
	checkCore := fs.Bool("check-core", false, "Compile sing-box config and validate with sing-box check")

	if err := fs.Parse(args); err != nil {
		return cfg, err
	}

	if *cfgFile != "" {
		raw, err := os.ReadFile(*cfgFile)
		if err != nil {
			return cfg, err
		}
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return cfg, err
		}
		var keys map[string]yaml.Node
		if err := yaml.Unmarshal(raw, &keys); err != nil {
			return cfg, err
		}
		_, cfg.ListenExplicit = keys["listen"]
		cfg.ConfigFile = *cfgFile
	}

	if v := os.Getenv("OPENMILI_LISTEN"); v != "" {
		cfg.Listen, cfg.ListenExplicit = v, true
	}
	if v := os.Getenv("OPENMILI_TLS_LISTEN"); v != "" {
		cfg.TLSListen = v
	}
	if v, ok := os.LookupEnv("OPENMILI_TRUSTED_PROXIES"); ok {
		cfg.TrustedProxies = nil
		for _, entry := range strings.Split(v, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			prefix, err := netip.ParsePrefix(entry)
			if err != nil {
				return cfg, fmt.Errorf("invalid trusted proxy CIDR %q: %w", entry, err)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
		}
	}
	if repo := os.Getenv("OPENMILI_REPO"); repo != "" {
		cfg.UpdateRepo = repo
		cfg.ReleaseBase = ""
	}
	cfg.ReleaseBase = envOr("OPENMILI_RELEASE_BASE", cfg.ReleaseBase)
	if v := os.Getenv("OPENMILI_DATA_DIR"); v != "" {
		cfg.DataDir = v
	}
	if v := os.Getenv("OPENMILI_SINGBOX_BIN"); v != "" {
		cfg.SingBoxBin = v
	}
	if v := os.Getenv("OPENMILI_PARTNER_HUB"); v != "" {
		cfg.PartnerHubURL = v
	}
	if v := os.Getenv("OPENMILI_PARTNER_ID"); v != "" {
		cfg.PartnerID = v
	}
	if v := os.Getenv("OPENMILI_PARTNER_SECRET"); v != "" {
		cfg.PartnerSecret = v
	}
	if strings.EqualFold(os.Getenv("OPENMILI_DEV_NO_AUTH"), "true") || os.Getenv("OPENMILI_DEV_NO_AUTH") == "1" {
		cfg.DevNoAuth = true
	}

	if *listen != "" {
		cfg.Listen, cfg.ListenExplicit = *listen, true
	}
	if *tlsListen != "" {
		cfg.TLSListen = *tlsListen
	}
	if *dataDir != "" {
		cfg.DataDir = *dataDir
	}
	if *sbBin != "" {
		cfg.SingBoxBin = *sbBin
	}
	if *clashPort > 0 {
		cfg.ClashAPIPort = *clashPort
	}
	if *partnerURL != "" {
		cfg.PartnerHubURL = *partnerURL
	}
	if *devNoAuth {
		cfg.DevNoAuth = true
	}
	cfg.SetAdminStdin, cfg.VerifyAdminPassword, cfg.CheckPort = *setAdminStdin, *verifyPassword, *checkPort
	cfg.IssuePanelCert, cfg.ACMEWebroot, cfg.HTTPSPort = *issuePanelCert, *acmeWebroot, *httpsPort
	cfg.RegisterInstall, cfg.RemoveInstall, cfg.UninstallWait = *registerInstall, *removeInstall, *uninstallWait
	cfg.ShowEdition = *showEdition
	cfg.ResetAdmin, cfg.ShowVersion, cfg.ShowInfo = *resetAdmin, *showVer, *showInfo
	cfg.SetAdmin, cfg.SetPort, cfg.SetPath = *setAdmin, *setPort, *setPath
	cfg.Disable2FA, cfg.ClearWhitelist = *disable2FA, *clearWl
	cfg.BackupFile, cfg.RestoreFile, cfg.CheckCore = *backupFile, *restoreFile, *checkCore

	absDir, err := filepath.Abs(cfg.DataDir)
	if err == nil {
		cfg.DataDir = absDir
	}
	// Container data may be restored from backup. Only read the dedicated
	// TLS listener, never a full privileged YAML config from this volume.
	if cfg.ConfigFile == "" && cfg.TLSListen == "" && os.Getenv("MILI_CONTAINER") == "1" {
		raw, err := os.ReadFile(filepath.Join(cfg.DataDir, ContainerTLSFile))
		if err == nil {
			var tls struct {
				Listen string `yaml:"tls_listen"`
			}
			if yaml.Unmarshal(raw, &tls) == nil && strings.HasPrefix(tls.Listen, ":") {
				if port, err := strconv.Atoi(tls.Listen[1:]); err == nil && port > 0 && port <= 65535 {
					cfg.TLSListen = ":" + strconv.Itoa(port)
				}
			}
		}
	}
	return cfg, nil
}

const ContainerTLSFile = "mili-https.yaml"

// ValidateListeners applies to server startup after resolving the database port.
func (cfg Config) ValidateListeners() error {
	if !cfg.DevNoAuth {
		return nil
	}
	for _, listen := range []string{cfg.Listen, cfg.TLSListen} {
		if listen == "" && cfg.Listen != "" {
			continue // HTTPS is optional.
		}
		host, _, err := net.SplitHostPort(listen)
		if err == nil {
			ip, parseErr := netip.ParseAddr(host)
			if parseErr == nil && ip.Unmap().IsLoopback() {
				continue
			}
		}
		return fmt.Errorf("dev-no-auth requires an explicit loopback listen address, got %q", listen)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
