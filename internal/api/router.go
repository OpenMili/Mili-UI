package api

import (
	"encoding/json"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/freenodes/ovpnbridge"
	"github.com/openmili/openmili-vpn/internal/maintenance"
	"github.com/openmili/openmili-vpn/internal/peer"
	"github.com/openmili/openmili-vpn/internal/store"
	"github.com/openmili/openmili-vpn/internal/tgbot"
	"github.com/openmili/openmili-vpn/internal/updates"
)

type Server struct {
	releases          *updates.Checker
	cfg               config.Config
	store             *store.Store
	coreMgr           *core.Manager
	certMgr           *certs.Manager
	ovpn              *ovpnbridge.TunnelBridge
	notifier          *tgbot.Notifier
	guard             *auth.Guard
	webDist           fs.FS
	mu                sync.Mutex
	settingsMu        sync.Mutex
	certMu            sync.Mutex
	uninstallMu       sync.Mutex
	uninstallQueuedAt time.Time
	queueUninstall    func(bool) error
}

func NewServer(cfg config.Config, st *store.Store, coreMgr *core.Manager, certMgr *certs.Manager, ovpn *ovpnbridge.TunnelBridge, notifier *tgbot.Notifier, webDist fs.FS) *Server {
	server := &Server{cfg: cfg, store: st, coreMgr: coreMgr, certMgr: certMgr, ovpn: ovpn, notifier: notifier, guard: auth.NewGuard(), webDist: webDist}
	source := updates.PanelSource(cfg.ConfigFile, cfg.UpdateRepo, cfg.ReleaseBase)
	server.releases = updates.New(source, config.Version, func() (string, bool) {
		if coreMgr == nil {
			return "", false
		}
		return coreMgr.InstalledVersion()
	}, cfg.DataDir)
	if install, err := maintenance.Load(cfg.ConfigFile, cfg.DataDir); err == nil {
		server.queueUninstall = install.QueueUninstall
	}
	return server
}

type accessLevel uint8

const (
	readAccess accessLevel = iota
	writeAccess
	adminAccess
)

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	pub := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, h) }
	rd := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.requireAuth(readAccess, h)) }
	wr := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.requireAuth(writeAccess, h)) }
	admin := func(p string, h http.HandlerFunc) { mux.HandleFunc(p, s.requireAuth(adminAccess, h)) }

	pub("GET /api/v1/health", s.handleHealth)
	pub("GET /api/v1/auth/status", s.handleAuthStatus)
	pub("POST /api/v1/auth/login", s.handleLogin)
	pub("POST /api/v1/auth/logout", s.handleLogout)
	pub("GET /sub/{token}", s.handleServeSubscription)
	pub("POST /api/v1/marketplace/webhooks", s.handleReceivePartnerWebhook)
	pub("GET /api/v1/mesh/ping", s.handleMeshPing)

	rd("GET /api/v1/bootstrap", s.handleBootstrap)
	rd("GET /api/v1/host", s.handleGetHost)
	rd("GET /api/v1/history", s.handleHistory)
	wr("POST /api/v1/host/probe-unlocks", s.handleProbeUnlocks)
	rd("GET /api/v1/connections", s.handleListConnections)
	wr("DELETE /api/v1/connections", s.handleCloseAllConnections)
	wr("DELETE /api/v1/connections/{id}", s.handleCloseConnection)
	rd("GET /api/v1/logs", s.handleListLogs)
	wr("DELETE /api/v1/logs", s.handleClearLogs)
	admin("GET /api/v1/core/config-preview", s.handleConfigPreview)
	wr("POST /api/v1/core/reload", s.handleReloadCore)
	rd("GET /api/v1/telemetry", s.handleTelemetryWS)

	rd("GET /api/v1/nodes", s.handleListNodes)
	wr("POST /api/v1/nodes", s.handleCreateNode)
	wr("POST /api/v1/nodes/batch", s.handleBatchNodes)
	rd("GET /api/v1/nodes/random-port", s.handleRandomFreePort)
	wr("PUT /api/v1/nodes/{id}", s.handleUpdateNode)
	wr("DELETE /api/v1/nodes/{id}", s.handleDeleteNode)
	wr("POST /api/v1/nodes/{id}/toggle", s.handleToggleNode)
	wr("POST /api/v1/nodes/{id}/clone", s.handleCloneNode)
	wr("POST /api/v1/nodes/{id}/reset-traffic", s.handleResetNodeTraffic)
	wr("POST /api/v1/nodes/{id}/reset-credentials", s.handleResetNodeCredentials)

	rd("GET /api/v1/subscriptions", s.handleListSubscriptions)
	wr("POST /api/v1/subscriptions", s.handleCreateSubscription)
	wr("POST /api/v1/subscriptions/batch", s.handleBatchSubscriptions)
	wr("POST /api/v1/subscriptions/create-batch", s.handleCreateBatch)
	wr("PUT /api/v1/subscriptions/{id}", s.handleUpdateSubscription)
	wr("DELETE /api/v1/subscriptions/{id}", s.handleDeleteSubscription)
	wr("POST /api/v1/subscriptions/{id}/toggle", s.handleToggleSubscription)
	wr("POST /api/v1/subscriptions/{id}/reset-token", s.handleResetSubscriptionToken)

	rd("GET /api/v1/outbounds/free/warp", s.handleGetWarp)
	wr("PUT /api/v1/outbounds/free/warp", s.handleUpdateWarp)
	wr("POST /api/v1/outbounds/free/warp/scan", s.handleScanWarp)
	rd("GET /api/v1/outbounds/free/vpngate", s.handleGetVpnGate)
	wr("PUT /api/v1/outbounds/free/vpngate", s.handleUpdateVpnGate)
	wr("POST /api/v1/outbounds/free/vpngate/fetch", s.handleFetchVpnGate)
	wr("POST /api/v1/outbounds/free/vpngate/{id}/toggle", s.handleToggleVpnGateNode)
	wr("POST /api/v1/outbounds/free/{id}/toggle", s.handleToggleAuxFree)
	wr("PUT /api/v1/outbounds/free/{id}/country", s.handleSetAuxFreeCountry)
	rd("GET /api/v1/outbounds/custom", s.handleListOutbounds)
	wr("POST /api/v1/outbounds/custom", s.handleAddOutbound)
	admin("POST /api/v1/outbounds/import", s.handleImportOutbounds)
	admin("POST /api/v1/outbounds/preview", s.handleOutboundPreview)
	wr("PUT /api/v1/outbounds/{id}", s.handleUpdateOutbound)
	wr("DELETE /api/v1/outbounds/{id}", s.handleDeleteOutbound)
	wr("POST /api/v1/outbounds/probe", s.handleProbeOutbounds)

	rd("GET /api/v1/marketplace/offers", s.handleListOffers)
	wr("POST /api/v1/marketplace/orders", s.handlePurchaseOffer)
	wr("POST /api/v1/marketplace/proxies/{id}/rotate", s.handleRotateResidentialIP)
	wr("POST /api/v1/marketplace/proxies/{id}/renew", s.handleRenewResidential)
	rd("GET /api/v1/marketplace/webhooks", s.handleListWebhooks)

	rd("GET /api/v1/routing/rules", s.handleListRules)
	wr("POST /api/v1/routing/rules", s.handleCreateRule)
	wr("POST /api/v1/routing/rules/batch", s.handleBatchRules)
	admin("POST /api/v1/routing/rules/reset", s.handleResetRules)
	wr("PUT /api/v1/routing/rules/{id}", s.handleUpdateRule)
	wr("DELETE /api/v1/routing/rules/{id}", s.handleDeleteRule)
	wr("POST /api/v1/routing/rules/{id}/toggle", s.handleToggleRule)
	wr("POST /api/v1/routing/rules/{id}/move", s.handleMoveRule)
	rd("POST /api/v1/routing/simulate", s.handleSimulateRouting)

	rd("GET /api/v1/settings", s.handleGetSettings)
	admin("PUT /api/v1/settings", s.handleUpdateSettings)
	rd("GET /api/v1/certs", s.handleListCerts)
	wr("POST /api/v1/certs", s.handleIssueCert)
	wr("POST /api/v1/certs/{id}/renew", s.handleRenewCert)
	wr("POST /api/v1/certs/{id}/auto-renew", s.handleToggleCertAutoRenew)
	wr("DELETE /api/v1/certs/{id}", s.handleDeleteCert)
	rd("GET /api/v1/dns", s.handleListDns)
	wr("POST /api/v1/dns", s.handleAddDns)
	wr("POST /api/v1/dns/{id}/toggle", s.handleToggleDns)
	wr("DELETE /api/v1/dns/{id}", s.handleDeleteDns)
	rd("GET /api/v1/hosts", s.handleListHosts)
	wr("POST /api/v1/hosts", s.handleAddHost)
	wr("DELETE /api/v1/hosts/{id}", s.handleDeleteHost)
	rd("GET /api/v1/rulesets", s.handleListRuleSets)
	wr("POST /api/v1/rulesets", s.handleAddRuleSet)
	wr("POST /api/v1/rulesets/update-all", s.handleUpdateAllRuleSets)
	wr("DELETE /api/v1/rulesets/{id}", s.handleDeleteRuleSet)
	admin("GET /api/v1/apikeys", s.handleListApiKeys)
	admin("POST /api/v1/apikeys", s.handleCreateApiKey)
	admin("DELETE /api/v1/apikeys/{id}", s.handleDeleteApiKey)
	admin("PUT /api/v1/apikeys/{id}/state", s.handleApiKeyState)
	rd("GET /api/v1/audit", s.handleListAuditLogs)
	admin("DELETE /api/v1/audit", s.handleClearAuditLogs)
	admin("GET /api/v1/system/updates", s.handleUpdates)
	admin("POST /api/v1/system/updates/check", s.handleUpdates)
	admin("GET /api/v1/system/updates/downloads", s.handleUpdateDownloads)
	admin("GET /api/v1/system/updates/core/versions", s.handleCoreVersions)
	admin("PUT /api/v1/system/updates/core/target", s.handleCoreTarget)
	admin("GET /api/v1/system/uninstall", s.handleUninstallStatus)
	admin("POST /api/v1/system/uninstall", s.handleUninstall)
	admin("GET /api/v1/backup/export", s.handleExportBackup)
	admin("POST /api/v1/backup/import", s.handleImportBackup)
	wr("POST /api/v1/notify/test", s.handleSendTestNotify)

	pub("/api/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, http.StatusNotFound, "endpoint not found") })
	pub("/", s.handleSPA)
	return s.wrapHTTPS(mux)
}

func (s *Server) clientIP(r *http.Request) string {
	return auth.ClientIP(r, s.cfg.TrustedProxies...)
}

func (s *Server) isHTTPS(r *http.Request) bool {
	return r.TLS != nil || (auth.FromTrustedProxy(r, s.cfg.TrustedProxies) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}

func (s *Server) wrapHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if settings, err := s.store.GetSettings(); err == nil && settings.ForceHTTPS {
			if s.isHTTPS(r) {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			} else if r.URL.Path != "/api/v1/health" {
				if host := s.httpsRedirectHost(r, settings.PanelCertID); host != "" {
					http.Redirect(w, r, "https://"+host+r.URL.RequestURI(), http.StatusPermanentRedirect)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) httpsRedirectHost(r *http.Request, certID *string) string {
	if auth.FromTrustedProxy(r, s.cfg.TrustedProxies) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "http") {
		return r.Host
	}
	_, port, err := net.SplitHostPort(s.cfg.TLSListen)
	if err != nil || r.Host == "" {
		return ""
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if certID != nil {
		if cert, err := s.store.GetCertificate(*certID); err == nil {
			if domain, err := certs.NormalizeCertificateDomain(cert.Domain); err == nil {
				host = domain
			}
		}
	}
	host = strings.Trim(host, "[]")
	if port == "443" && !strings.Contains(host, ":") {
		return host
	}
	return net.JoinHostPort(host, port)
}

func (s *Server) requireAuth(level accessLevel, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.DevNoAuth {
			next(w, r)
			return
		}
		settings, err := s.store.GetSettings()
		if err != nil {
			writeErr(w, http.StatusServiceUnavailable, "load access settings failed")
			return
		}
		if !auth.IsIPAllowed(settings.LoginIpWhitelist, s.clientIP(r)) {
			writeErr(w, http.StatusForbidden, "ip address not in admin whitelist")
			return
		}
		if _, ok := s.authenticateRequest(r, level); !ok {
			writeErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r)
	}
}

func (s *Server) authenticateRequest(r *http.Request, level accessLevel) (string, bool) {
	if s.cfg.DevNoAuth {
		return "dev-admin", true
	}
	if rawKey := strings.TrimSpace(r.Header.Get("X-API-Key")); rawKey != "" {
		if level == adminAccess {
			return "", false
		}
		meta, ok := s.store.VerifyApiKey(rawKey)
		if !ok || (level == writeAccess && meta.Scope != "read-write") {
			return "", false
		}
		return "apikey:" + meta.Name, true
	}
	claims := s.authenticateSession(r)
	if claims == nil {
		return "", false
	}
	return claims.Sub, true
}

func (s *Server) authenticateSession(r *http.Request) *auth.Claims {
	var tok string
	if hdr := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(hdr), "bearer ") {
		tok = strings.TrimSpace(hdr[7:])
	} else if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		tok = c.Value
	}
	if tok == "" {
		return nil
	}
	sec, err := s.store.JWTSecret()
	if err != nil || len(sec) == 0 {
		return nil
	}
	claims, err := auth.ParseJWT(sec, tok)
	if err != nil {
		return nil
	}
	version, err := s.store.JWTVersion()
	if err != nil || claims.Ver != version {
		return nil
	}
	return claims
}

func (s *Server) handleMeshPing(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.store.GetSettings()
	if !peer.ValidateMeshToken(settings, r.Header.Get("X-OpenMili-Mesh-Token")) {
		writeErr(w, http.StatusUnauthorized, "invalid mesh token")
		return
	}
	nodes, _ := s.store.ListNodes()
	writeJSON(w, http.StatusOK, peer.BuildMeshStatus(settings, s.coreMgr.CollectHostStatus(), len(nodes)))
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if s.webDist == nil {
		http.Error(w, "OpenMili-VPN API ready (frontend dist not embedded)", http.StatusOK)
		return
	}
	clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if clean == "" {
		clean = "index.html"
	}
	if settings, _ := s.store.GetSettings(); settings.WebPath != "" && settings.WebPath != "/" {
		wp := strings.Trim(settings.WebPath, "/")
		isStatic := strings.HasPrefix(clean, "assets/") || clean == "favicon.svg"
		inWebPath := clean == wp || strings.HasPrefix(clean, wp+"/")
		if inWebPath {
			if clean == wp {
				clean = "index.html"
			} else {
				clean = strings.TrimPrefix(clean, wp+"/")
			}
		} else if !isStatic {
			_, authed := s.authenticateRequest(r, readAccess)
			if !authed && !s.cfg.DevNoAuth {
				http.NotFound(w, r)
				return
			}
		}
	}
	if clean != "" && clean != "index.html" {
		if f, err := s.webDist.Open(clean); err == nil {
			_ = f.Close()
			if stat, err := fs.Stat(s.webDist, clean); err == nil && !stat.IsDir() {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + clean
				http.FileServer(http.FS(s.webDist)).ServeHTTP(w, r2)
				return
			}
		}
	}
	idx, err := s.webDist.Open("index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer idx.Close()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.Copy(w, idx)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
