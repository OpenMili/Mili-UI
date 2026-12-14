package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/probe"
)

var wsUpgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	state := "unavailable"
	if s.coreMgr != nil {
		state = s.coreMgr.ApplyStatus()
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": config.Version, "edition": edition.Name, "core": state})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "load authentication settings failed")
		return
	}
	actor, authed := s.authenticateRequest(r, readAccess)
	if !s.cfg.DevNoAuth && !auth.IsIPAllowed(settings.LoginIpWhitelist, s.clientIP(r)) {
		actor, authed = "", false
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authRequired": !s.cfg.DevNoAuth, "authenticated": authed, "username": actor,
		"twoFactorEnabled": settings.TwoFactorEnabled, "webPath": settings.WebPath, "version": config.Version, "language": settings.Language,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := s.clientIP(r)
	version, versionErr := s.store.JWTVersion()
	settings, err := s.store.GetSettings()
	if versionErr != nil || err != nil {
		writeErr(w, http.StatusInternalServerError, "load authentication settings failed")
		return
	}
	if settings.LoginIpWhitelist != "" && !auth.IsIPAllowed(settings.LoginIpWhitelist, ip) {
		s.store.AppendAuditLog("anonymous", ip, "Login Denied (IP Whitelist)", settings.AdminUsername, "denied")
		writeErr(w, http.StatusForbidden, "ip not allowed")
		return
	}
	if banned, until := s.guard.IsBanned(ip, time.Now()); banned {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, retry after "+until.Format("15:04:05"))
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TotpCode string `json:"totpCode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !s.store.VerifyAdminLogin(strings.TrimSpace(req.Username), req.Password) {
		banned := s.guard.RecordFailure(ip, settings.Fail2banThreshold, settings.Fail2banBanMinutes, time.Now())
		s.store.AppendAuditLog(req.Username, ip, "Login Failed", "Admin Panel", "denied")
		if banned {
			_ = s.notifier.SendAlert(settings, "Security Alert: IP Banned", "Fail2ban banned IP "+ip)
		}
		writeErr(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if settings.TwoFactorEnabled && !auth.VerifyTOTP(settings.TwoFactorSecret, req.TotpCode, time.Now()) {
		s.guard.RecordFailure(ip, settings.Fail2banThreshold, settings.Fail2banBanMinutes, time.Now())
		s.store.AppendAuditLog(req.Username, ip, "Login 2FA Failed", "TOTP", "denied")
		writeErr(w, http.StatusUnauthorized, "invalid 2FA TOTP code")
		return
	}
	s.guard.ClearFailures(ip)
	sec, err := s.store.JWTSecret()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "jwt secret missing")
		return
	}
	tok, err := auth.IssueJWT(sec, settings.AdminUsername, auth.DefaultTokenTTL, version)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "issue token failed")
		return
	}
	isHTTPS := s.isHTTPS(r)
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Value: tok, Path: "/", HttpOnly: true, Secure: isHTTPS,
		SameSite: http.SameSiteLaxMode, MaxAge: int(auth.DefaultTokenTTL.Seconds()),
	})
	if settings.TgEvents.LoginAlert {
		go func(st model.PanelSettings, user, clientIP string) {
			_ = s.notifier.SendAlert(st, "Admin Login", user+" signed in from "+clientIP)
		}(settings, settings.AdminUsername, ip)
	}
	s.store.AppendAuditLog(settings.AdminUsername, ip, "Admin Login", "Web Console", "ok")
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "username": settings.AdminUsername, "token": tok})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if claims := s.authenticateSession(r); claims != nil {
		if err := s.store.RevokeSessions(claims.Ver); err != nil {
			writeErr(w, http.StatusInternalServerError, "revoke sessions failed")
			return
		}
	}
	isHTTPS := s.isHTTPS(r)
	http.SetCookie(w, &http.Cookie{Name: auth.SessionCookieName, Value: "", Path: "/", HttpOnly: true, Secure: isHTTPS, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.store.GetSettings()
	nodes, _ := s.store.ListNodes()
	subs, _ := s.store.ListSubscriptions()
	warp, _ := s.store.GetWarp()
	vg, _ := s.store.GetVpnGate()
	aux, _ := s.store.GetAuxFreeNodes()
	outbounds, _ := s.store.ListOutbounds()
	rules, _ := s.store.ListRoutingRules()
	certsList, _ := s.store.ListCertificates()
	refreshCertificates(certsList)
	dnsList, _ := s.store.ListDnsUpstreams()
	hostsList, _ := s.store.ListHostMappings()
	rsList, _ := s.coreMgr.RuleSets()
	apiKeys, _ := s.store.ListApiKeys()
	auditLogs, _ := s.store.ListAuditLogs()
	provProxies, _ := s.store.ListProvisionedProxies()
	whEvents, _ := s.store.ListWebhookEvents()
	providerOrders, _ := s.store.ListProviderOrders()
	if !s.cfg.DevNoAuth && s.authenticateSession(r) == nil {
		for i := range providerOrders {
			providerOrders[i].CheckoutURL = ""
		}
	}
	for i := range provProxies {
		if provProxies[i].ProviderAllocationID == "" {
			provProxies[i].Status = "legacy"
		}
	}
	s.refreshNodeShareURIs(nodes, subs)
	for i := range nodes {
		nodes[i].Credentials.PrivateKey = ""
	}
	if settings.TelegramBotToken != "" {
		settings.TelegramBotToken = maskSecret(settings.TelegramBotToken)
	}
	if settings.TwoFactorEnabled {
		settings.TwoFactorSecret = ""
	}
	_, httpsPort, _ := net.SplitHostPort(s.cfg.TLSListen)
	writeJSON(w, http.StatusOK, model.PanelSnapshot{
		HTTPSPort: httpsPort,
		Host:      s.coreMgr.CollectHostStatus(), Telemetry: s.coreMgr.TelemetrySnapshot(), Connections: s.coreMgr.ListConnections(),
		Logs: s.coreMgr.ListLogs(), Nodes: nodes, Subscriptions: subs, Warp: warp, VpnGate: vg, AuxFreeNodes: aux,
		Outbounds: outbounds, Rules: rules, Offers: []model.ResidentialOffer{}, ProvisionedProxies: provProxies,
		WebhookEvents: verifiedEvents(whEvents), ProviderOrders: providerOrders, Settings: settings, Certificates: certsList, DnsUpstreams: dnsList,
		HostMappings: hostsList, RuleSets: rsList, ApiKeys: apiKeys, AuditLogs: auditLogs,
	})
}

func (s *Server) handleGetHost(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.coreMgr.CollectHostStatus())
}

func (s *Server) handleProbeUnlocks(w http.ResponseWriter, r *http.Request) {
	unlocks := probe.ProbeHostUnlocks()
	_ = s.store.SaveHostUnlocks(unlocks)
	writeJSON(w, http.StatusOK, map[string]any{"hostUnlocks": unlocks})
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.coreMgr.ListConnections())
}

func (s *Server) handleCloseConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.coreMgr.CloseConnection(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadGateway, "sing-box could not close the connection")
		return
	}
	writeOK(w)
}

func (s *Server) handleCloseAllConnections(w http.ResponseWriter, r *http.Request) {
	if err := s.coreMgr.CloseAllConnections(r.Context()); err != nil {
		writeErr(w, http.StatusBadGateway, "sing-box could not close the connections")
		return
	}
	writeOK(w)
}

func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, s.coreMgr.ListLogs())
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	s.coreMgr.ClearLogs()
	writeOK(w)
}

func (s *Server) handleConfigPreview(w http.ResponseWriter, r *http.Request) {
	compiled, err := s.coreMgr.CompileCurrent()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"json": string(compiled)})
}

func (s *Server) handleReloadCore(w http.ResponseWriter, r *http.Request) {
	if err := s.coreMgr.Retry(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("X-OpenMili-Core-Status", s.coreMgr.ApplyStatus())
	s.store.AppendAuditLog("admin", s.clientIP(r), "Core Reload", "sing-box", "ok")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "logs": s.coreMgr.ListLogs(), "host": s.coreMgr.CollectHostStatus()})
}

func maskSecret(v string) string {
	s := strings.TrimSpace(v)
	if len(s) <= 8 {
		return "••••••••"
	}
	return s[:4] + "••••" + s[len(s)-4:]
}

func (s *Server) handleTelemetryWS(w http.ResponseWriter, r *http.Request) {
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	interval := edition.PushInterval()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	sequence := 0
	send := func() error {
		pts := s.coreMgr.TelemetrySnapshot()
		var latest *model.TelemetryPoint
		if len(pts) > 0 {
			latest = &pts[len(pts)-1]
		}
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		frame := map[string]any{"host": s.coreMgr.CollectHostStatus(), "point": latest, "connections": s.coreMgr.ListConnections()}
		// Send only volatile fields. Tokens and credentials never enter the telemetry feed.
		if sequence%int(10*time.Second/interval) == 0 {
			if !s.cfg.DevNoAuth {
				if _, ok := s.authenticateRequest(r, readAccess); !ok {
					return http.ErrAbortHandler
				}
			}
			if items, e := s.store.ListSubscriptions(); e == nil {
				usage := make([]map[string]any, 0, len(items))
				for _, v := range items {
					usage = append(usage, map[string]any{"id": v.ID, "enabled": v.Enabled, "pauseReason": v.PauseReason, "usedUpGB": v.UsedUpGB, "usedDownGB": v.UsedDownGB, "cyclePolicy": v.CyclePolicy, "expiresAt": v.ExpiresAt})
				}
				frame["subscriptionUsage"] = usage
			}
			if items, e := s.store.ListNodes(); e == nil {
				usage := make([]map[string]any, 0, len(items))
				for _, v := range items {
					usage = append(usage, map[string]any{"id": v.ID, "enabled": v.Enabled, "usedUpGB": v.UsedUpGB, "usedDownGB": v.UsedDownGB, "cyclePolicy": v.CyclePolicy})
				}
				frame["nodeUsage"] = usage
			}
			if items, e := s.store.ListRoutingRules(); e == nil {
				hits := map[string]int64{}
				for _, v := range items {
					hits[v.ID] = v.HitCount
				}
				frame["hits"] = hits
			}
		}
		sequence++
		return conn.WriteJSON(frame)
	}
	if err := send(); err != nil {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if err := send(); err != nil {
				return
			}
		}
	}
}
