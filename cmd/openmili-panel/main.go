package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/openmili/openmili-vpn/internal/api"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/freenodes/ovpnbridge"
	"github.com/openmili/openmili-vpn/internal/store"
	"github.com/openmili/openmili-vpn/internal/tgbot"
	"github.com/openmili/openmili-vpn/internal/updates"
	webassets "github.com/openmili/openmili-vpn/web"
)

func main() {
	edition.Apply()
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	if cfg.ShowEdition {
		fmt.Println(edition.Name)
		return
	}
	if cfg.ShowVersion {
		fmt.Printf("Mili-UI %s %s\n", config.Version, edition.Name)
		return
	}

	if handled, err := runVersionCommand(cfg); handled {
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if handled, err := runInstallOperation(cfg); handled {
		if err != nil {
			log.Fatal(err)
		}
		return
	}

	st, initPassword, err := store.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("failed to open sqlite store (%s): %v", cfg.DataDir, err)
	}
	defer st.Close()

	if handled := runCLIAction(cfg, st); handled {
		return
	}

	if initPassword != "" {
		settings, _ := st.GetSettings()
		displayAddr := cfg.Listen
		if len(displayAddr) > 0 && displayAddr[0] == ':' {
			displayAddr = "127.0.0.1" + displayAddr
		}
		fmt.Println("====================================================")
		fmt.Println("  Mili-sing-box-ui (Mili-UI) initialized (first boot)")
		fmt.Printf("  Panel URL : http://%s%s\n", displayAddr, settings.WebPath)
		fmt.Printf("  Username  : %s\n", settings.AdminUsername)
		fmt.Printf("  Password  : %s\n", initPassword)
		fmt.Println("====================================================")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if !cfg.ListenExplicit {
		if s, err := st.GetSettings(); err == nil && s.ListenPort >= 1 && s.ListenPort <= 65535 {
			cfg.Listen = ":" + strconv.Itoa(s.ListenPort)
		}
	}

	if err := cfg.ValidateListeners(); err != nil {
		log.Fatal(err)
	}

	pidPath := filepath.Join(cfg.DataDir, "openmili-panel.pid")
	_ = os.WriteFile(pidPath, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	defer func() { _ = os.Remove(pidPath) }()

	notifier := tgbot.NewNotifier()
	certMgr := certs.NewManager(cfg.DataDir)
	ovpn := ovpnbridge.NewTunnelBridge(cfg.DataDir)
	defer ovpn.StopAll()

	if vg, err := st.GetVpnGate(); err == nil && vg.Enabled {
		updated := false
		for i := range vg.Nodes {
			if vg.Nodes[i].Active {
				if p, bErr := ovpn.StartBridge(vg.Nodes[i].ID, fmt.Sprintf("%s:%d", vg.Nodes[i].IP, vg.Nodes[i].Port), vg.Nodes[i].OvpnConfig, vg.IsolationMode); bErr == nil {
					vg.Nodes[i].BridgePort = &p
					updated = true
				} else {
					vg.Nodes[i].BridgePort = nil
					log.Printf("VPNGate node %q unavailable: %v", vg.Nodes[i].ID, bErr)
					updated = true
				}
			}
		}
		if updated {
			_ = st.SaveVpnGate(vg)
		}
	}

	coreMgr := core.NewManager(st, cfg.SingBoxBin, cfg.ClashAPIPort)
	coreMgr.SetNotifier(notifier)
	coreMgr.Start(ctx)
	defer coreMgr.Stop()

	hupCh := make(chan os.Signal, 1)
	signal.Notify(hupCh, syscall.SIGHUP)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-hupCh:
				if err := coreMgr.Reload(); err != nil {
					log.Printf("[openmili-panel] SIGHUP reload failed: %v", err)
				}
			}
		}
	}()

	var webDist fs.FS
	if distFS, err := webassets.DistFS(); err == nil {
		webDist = distFS
	}

	var tlsListener net.Listener
	if cfg.TLSListen != "" {
		tlsListener, err = net.Listen("tcp", cfg.TLSListen)
		if err != nil {
			log.Printf("[openmili-panel] HTTPS listener unavailable: %v", err)
			cfg.TLSListen = ""
		} else {
			defer tlsListener.Close()
		}
	}
	srv := api.NewServer(cfg, st, coreMgr, certMgr, ovpn, notifier, webDist)
	handler := srv.Handler()
	go srv.RunCertificateRenewals(ctx)
	go srv.RunUpdateChecks(ctx)
	httpSrv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	var tlsSrv *http.Server
	if cfg.TLSListen != "" {
		tlsSrv = &http.Server{
			Addr:              cfg.TLSListen,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			TLSConfig: &tls.Config{
				MinVersion: tls.VersionTLS12,
				GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
					s, err := st.GetSettings()
					if err == nil && s.SubCertID != nil && hello.ServerName != "" {
						if c, e := st.GetCertificate(*s.SubCertID); e == nil {
							if pair, e := tls.LoadX509KeyPair(c.CertPath, c.KeyPath); e == nil && pair.Leaf != nil && pair.Leaf.VerifyHostname(hello.ServerName) == nil {
								return &pair, nil
							}
						}
					}
					if err == nil && s.PanelCertID != nil && *s.PanelCertID != "" {
						if c, cErr := st.GetCertificate(*s.PanelCertID); cErr == nil {
							pair, pErr := tls.LoadX509KeyPair(c.CertPath, c.KeyPath)
							if pErr == nil {
								return &pair, nil
							}
						}
					}
					cp, kp, err := st.DefaultTLSPaths()
					if err != nil {
						return nil, err
					}
					pair, err := tls.LoadX509KeyPair(cp, kp)
					return &pair, err
				},
			},
		}
		go func() {
			log.Printf("[openmili-panel] HTTPS listening on %s", cfg.TLSListen)
			if err := tlsSrv.ServeTLS(tlsListener, "", ""); err != nil && err != http.ErrServerClosed {
				log.Printf("[openmili-panel] https server error: %v", err)
			}
		}()
	}

	go func() {
		log.Printf("[openmili-panel] %s listening on %s (dataDir=%s)", config.Version, cfg.Listen, cfg.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("[openmili-panel] shutting down cleanly...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if tlsSrv != nil {
		_ = tlsSrv.Shutdown(shutdownCtx)
	}
	_ = httpSrv.Shutdown(shutdownCtx)
}

var webPathRe = regexp.MustCompile(`^/[a-zA-Z0-9_-]{3,}$`)

func runCLIAction(cfg config.Config, st *store.Store) bool {
	switch {
	case cfg.ShowCoreTarget:
		s, err := st.GetSettings()
		if err != nil {
			log.Fatal(err)
		}
		target, ok := updates.CoreTarget(s.CoreUpdateTarget)
		if !ok {
			target = "keep"
		}
		fmt.Println(target)
		return true
	case cfg.SetAdminStdin != "":
		if err := configureAdminFromReader(st, cfg.SetAdminStdin, os.Stdin, os.Stdout); err != nil {
			log.Fatal(err)
		}
		return true
	case cfg.VerifyAdminPassword:
		if err := verifyAdminFromReader(st, os.Stdin); err != nil {
			log.Fatal(err)
		}
		return true
	case cfg.IssuePanelCert != "":
		if err := enablePanelHTTPS(cfg, st); err != nil {
			log.Fatal(err)
		}
		return true
	}
	if cfg.ResetAdmin {
		pwd, err := st.ResetAdminCredentials()
		if err != nil {
			log.Fatalf("reset admin failed: %v", err)
		}
		s, _ := st.GetSettings()
		fmt.Printf("USERNAME=%s\nPASSWORD=%s\nWEB_PATH=%s\nLISTEN_PORT=%d\n", s.AdminUsername, pwd, s.WebPath, s.ListenPort)
		return true
	}
	if cfg.ShowInfo {
		host, local := loginHost(cfg.DataDir)
		fmt.Printf("EDITION=%s\nPANEL_HOST=%s\nLOCAL_ADDRESS=%t\n", edition.Name, host, local)
		s, _ := st.GetSettings()
		tlsDomain := ""
		if s.PanelCertID != nil && cfg.TLSListen != "" {
			if cert, err := st.GetCertificate(*s.PanelCertID); err == nil {
				tlsDomain = cert.Domain
			}
		}
		fmt.Printf("TLS_DOMAIN=%s\nTLS_PORT=%d\n", tlsDomain, addressPort(cfg.TLSListen))
		nodes, _ := st.ListNodes()
		subs, _ := st.ListSubscriptions()
		enabledNodes := 0
		for _, n := range nodes {
			if n.ID == "node-1" && n.Enabled {
				fmt.Printf("NODE_PORT=%d\n", n.Port)
			}
			if n.Enabled {
				enabledNodes++
			}
		}
		httpPort := s.ListenPort
		if cfg.ListenExplicit && addressPort(cfg.Listen) != 0 {
			httpPort = addressPort(cfg.Listen)
		}
		fmt.Printf("VERSION=%s\nLISTEN=%s\nLISTEN_PORT=%d\nWEB_PATH=%s\nUSERNAME=%s\nTWO_FACTOR=%v\nIP_WHITELIST=%s\nNODES_ENABLED=%d\nNODES_TOTAL=%d\nSUBS_TOTAL=%d\nDATA_DIR=%s\n",
			config.Version, cfg.Listen, httpPort, s.WebPath, s.AdminUsername, s.TwoFactorEnabled, s.LoginIpWhitelist, enabledNodes, len(nodes), len(subs), cfg.DataDir)
		return true
	}
	if cfg.SetAdmin != "" {
		user, pass, ok := strings.Cut(cfg.SetAdmin, ":")
		if !ok {
			user, pass = cfg.SetAdmin, os.Getenv("OPENMILI_ADMIN_PASS")
		}
		if strings.TrimSpace(user) == "" || len(pass) < 6 {
			log.Fatalf("invalid --set-admin: username required and password >= 6 chars")
		}
		s, err := st.GetSettings()
		if err != nil {
			log.Fatalf("load settings: %v", err)
		}
		s.AdminUsername = strings.TrimSpace(user)
		if err := st.SaveSettingsWithPassword(s, pass); err != nil {
			log.Fatalf("save admin credentials: %v", err)
		}
		fmt.Printf("OK USERNAME=%s\n", s.AdminUsername)
		return true
	}
	if cfg.SetPort > 0 {
		if cfg.SetPort < 1 || cfg.SetPort > 65535 {
			log.Fatalf("invalid port: %d", cfg.SetPort)
		}
		s, err := st.GetSettings()
		if err != nil {
			log.Fatalf("load settings: %v", err)
		}
		s.ListenPort = cfg.SetPort
		if err := st.SaveSettings(s); err != nil {
			log.Fatalf("save port: %v", err)
		}
		fmt.Printf("OK LISTEN_PORT=%d\n", s.ListenPort)
		return true
	}
	if cfg.SetPath != "" {
		p := strings.TrimSpace(cfg.SetPath)
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if !webPathRe.MatchString(p) {
			log.Fatalf("invalid web path: must match ^/[a-zA-Z0-9_-]{3,}$")
		}
		s, err := st.GetSettings()
		if err != nil {
			log.Fatalf("load settings: %v", err)
		}
		s.WebPath = p
		if err := st.SaveSettings(s); err != nil {
			log.Fatalf("save web path: %v", err)
		}
		fmt.Printf("OK WEB_PATH=%s\n", s.WebPath)
		return true
	}
	if cfg.Disable2FA {
		s, err := st.GetSettings()
		if err != nil {
			log.Fatalf("load settings: %v", err)
		}
		s.TwoFactorEnabled = false
		if err := st.SaveSettings(s); err != nil {
			log.Fatalf("disable 2fa: %v", err)
		}
		fmt.Println("OK TWO_FACTOR=false")
		return true
	}
	if cfg.ClearWhitelist {
		s, err := st.GetSettings()
		if err != nil {
			log.Fatalf("load settings: %v", err)
		}
		s.LoginIpWhitelist = ""
		if err := st.SaveSettings(s); err != nil {
			log.Fatalf("clear whitelist: %v", err)
		}
		fmt.Println("OK IP_WHITELIST=")
		return true
	}
	if cfg.BackupFile != "" {
		raw, err := st.ExportBackupJSON()
		if err != nil {
			log.Fatalf("export backup: %v", err)
		}
		if err := os.MkdirAll(filepath.Dir(cfg.BackupFile), 0o755); err != nil {
			log.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(cfg.BackupFile, raw, 0o600); err != nil {
			log.Fatalf("write backup: %v", err)
		}
		fmt.Printf("OK BACKUP=%s BYTES=%d\n", cfg.BackupFile, len(raw))
		return true
	}
	if cfg.RestoreFile != "" {
		raw, err := os.ReadFile(cfg.RestoreFile)
		if err != nil {
			log.Fatalf("read backup: %v", err)
		}
		if err := st.ImportBackupJSON(raw); err != nil {
			log.Fatalf("restore backup: %v", err)
		}
		fmt.Printf("OK RESTORED=%s\n", cfg.RestoreFile)
		return true
	}
	if cfg.CheckCore {
		cm := core.NewManager(st, cfg.SingBoxBin, cfg.ClashAPIPort)
		checked, err := cm.CheckCurrent()
		if err != nil {
			log.Fatalf("check core: %v", err)
		}
		if checked {
			fmt.Println("OK SINGBOX_CHECK")
		} else {
			fmt.Println("OK COMPILED_ONLY")
		}
		return true
	}
	return false
}
