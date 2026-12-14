package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
	"github.com/openmili/openmili-vpn/internal/store"
)

func writeOK(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) }

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	rules, _ := s.store.ListRoutingRules()
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) handleSimulateRouting(w http.ResponseWriter, r *http.Request) {
	var req routing.SimulateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	nodes, _ := s.store.ListNodes()
	subs, _ := s.store.ListSubscriptions()
	rules, _ := s.store.ListRoutingRules()
	if !routing.ValidTestTarget(req.Target) || req.InboundPort < 0 || req.InboundPort > 65535 || (req.InboundPort != 0 && (req.NodeID != "" || req.SubscriptionID != "")) {
		writeErr(w, 400, "invalid target")
		return
	}
	sets, _ := s.coreMgr.RuleSets()
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	type match struct{ hit, known bool }
	cache := map[string]match{}
	result := routing.SimulateWithSets(req, nodes, subs, rules, func(tag, host string) (bool, bool) {
		if v, ok := cache[tag]; ok {
			return v.hit, v.known
		}
		for _, set := range sets {
			if set.Tag == tag && set.Enabled {
				hit, known := s.coreMgr.MatchSet(ctx, set, host)
				cache[tag] = match{hit, known}
				return hit, known
			}
		}
		return false, false
	})
	tags, err := s.coreMgr.RouteOutboundTypes()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not resolve effective outbound")
		return
	}
	usable := tags[result.FinalOutbound] != ""
	if len(result.OutboundTags) > 0 {
		result.OutboundTags = routing.ActiveExits(model.RoutingRule{OutboundTag: result.FinalOutbound, OutboundTags: result.OutboundTags}, tags)
		usable = len(result.OutboundTags) > 0
	}
	if !usable {
		for i := range result.Steps {
			if result.Steps[i].Hit {
				result.Steps[i].Note = "configured outbound is unavailable; traffic is blocked"
			}
		}
		result.FinalOutbound = "block"
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.store.GetSettings()
	if settings.TelegramBotToken != "" {
		settings.TelegramBotToken = maskSecret(settings.TelegramBotToken)
	}
	if settings.TwoFactorEnabled {
		settings.TwoFactorSecret = ""
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	current, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load panel settings failed")
		return
	}
	raw := make(map[string]any)
	if err := decodeJSON(r, &raw); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid settings json")
		return
	}
	enrollmentCode, _ := raw["totpCode"].(string)
	delete(raw, "totpCode")
	var password string
	if value, exists := raw["newPassword"]; exists {
		var ok bool
		password, ok = value.(string)
		if !ok || (password != "" && (len(password) < 8 || len(password) > 72)) {
			writeErr(w, http.StatusBadRequest, "new password must be empty or between 8 and 72 bytes")
			return
		}
		delete(raw, "newPassword")
	}
	currBytes, _ := json.Marshal(current)
	merged := make(map[string]any)
	_ = json.Unmarshal(currBytes, &merged)
	for k, v := range raw {
		merged[k] = v
	}
	nextBytes, _ := json.Marshal(merged)
	var next model.PanelSettings
	if err := json.Unmarshal(nextBytes, &next); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Only the dedicated update endpoint verifies and changes release choices.
	next.CoreUpdateTarget = current.CoreUpdateTarget
	if err := model.ValidateSubscriptionTemplates(next.SubscriptionTemplates); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if next.MonthlyQuotaGB < 0 || next.BillingResetDay < 1 || next.BillingResetDay > 28 || (next.BillingMode != "unidirectional" && next.BillingMode != "bidirectional") {
		writeErr(w, 400, "invalid traffic policy")
		return
	}
	if _, err := time.LoadLocation(next.Timezone); err != nil {
		writeErr(w, 400, "unknown time zone")
		return
	}
	next.AdminUsername = strings.TrimSpace(next.AdminUsername)
	next.WebPath = strings.TrimSpace(next.WebPath)
	if next.AdminUsername == "" {
		writeErr(w, http.StatusBadRequest, "admin username cannot be empty")
		return
	}
	if !settingsWebPathRe.MatchString(next.WebPath) {
		writeErr(w, http.StatusBadRequest, "invalid webPath (must match ^/[a-zA-Z0-9_-]{3,}$)")
		return
	}
	if next.ListenPort < 1 || next.ListenPort > 65535 {
		writeErr(w, http.StatusBadRequest, "invalid listenPort (1-65535)")
		return
	}
	if strings.Contains(next.TelegramBotToken, "••••") {
		next.TelegramBotToken = current.TelegramBotToken
	}
	if next.TwoFactorSecret == "" {
		next.TwoFactorSecret = current.TwoFactorSecret
	}
	if next.TwoFactorEnabled && (!current.TwoFactorEnabled || next.TwoFactorSecret != current.TwoFactorSecret) && !auth.VerifyTOTP(next.TwoFactorSecret, enrollmentCode, time.Now()) {
		writeErr(w, http.StatusBadRequest, "invalid 2FA TOTP code")
		return
	}
	for _, pair := range [][2]*string{{current.PanelCertID, next.PanelCertID}, {current.SubCertID, next.SubCertID}} {
		if pair[1] == nil || *pair[1] == "" || pair[0] != nil && *pair[0] == *pair[1] {
			continue
		}
		cert, e := s.store.GetCertificate(*pair[1])
		if e != nil {
			writeErr(w, 400, "unknown certificate")
			return
		}
		certs.Inspect(&cert, time.Now())
		if cert.Status == "error" {
			writeErr(w, 400, "certificate unusable, reissue first")
			return
		}
	}
	if err := s.store.SaveSettingsWithPassword(next, password); err != nil {
		writeErr(w, http.StatusInternalServerError, "save panel settings failed")
		return
	}
	if next.BbrMode != current.BbrMode && runtime.GOOS == "linux" && !s.coreMgr.CollectHostStatus().InContainer {
		cc := "bbr"
		if next.BbrMode == "cubic" {
			cc = "cubic"
		}
		if out, err := exec.Command("sysctl", "-w", "net.core.default_qdisc=fq", "net.ipv4.tcp_congestion_control="+cc).CombinedOutput(); err != nil {
			s.coreMgr.AppendLog("WARN", "network", "bbr sysctl skipped: "+strings.TrimSpace(string(out)))
		} else {
			s.coreMgr.AppendLog("INFO", "network", "applied TCP congestion control: "+cc)
		}
	}
	if strings.TrimSpace(next.CustomShareHost) != strings.TrimSpace(current.CustomShareHost) ||
		strings.TrimSpace(next.CustomShareHostV6) != strings.TrimSpace(current.CustomShareHostV6) ||
		next.IPv6Enabled != current.IPv6Enabled ||
		next.DefaultShareAddress != current.DefaultShareAddress {
		if allNodes, err := s.store.ListNodes(); err == nil {
			for _, n := range allNodes {
				n.ShareURI = inbound.BuildShareURI(s.resolveShareHostForStack(n.IPStack), n.Protocol, n.Port, n.Remark, n.Credentials)
				if !writeStoreError(w, s.store.SaveNode(n)) {
					return
				}
			}
		}
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Update Panel Settings", "settings", "ok")
	coreChanged := next.BillingMode != current.BillingMode || next.MonthlyQuotaGB != current.MonthlyQuotaGB || next.BillingResetDay != current.BillingResetDay || next.AutoSuspendOnQuota != current.AutoSuspendOnQuota || next.Timezone != current.Timezone || next.LogLevel != current.LogLevel || next.DnsStrategy != current.DnsStrategy ||
		next.SniffEnabled != current.SniffEnabled || next.IPv6Enabled != current.IPv6Enabled
	if coreChanged {
		if !s.applyCore(w) {
			return
		}
	}
	s.coreMgr.InvalidateHostCache()
	resp := next
	if resp.TelegramBotToken != "" {
		resp.TelegramBotToken = maskSecret(resp.TelegramBotToken)
	}
	if resp.TwoFactorEnabled {
		resp.TwoFactorSecret = ""
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListCerts(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListCertificates()
	refreshCertificates(list)
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleIssueCert(w http.ResponseWriter, r *http.Request) {
	var req certs.IssueParams
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid cert request")
		return
	}
	s.certMu.Lock()
	defer s.certMu.Unlock()
	cert, err := s.certMgr.IssueContext(r.Context(), req, s.cfg.ACMEWebroot)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !writeStoreError(w, s.store.SaveCertificate(cert)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Issue TLS Certificate", cert.Domain, "ok")
	writeJSON(w, http.StatusCreated, cert)
}

func (s *Server) handleRenewCert(w http.ResponseWriter, r *http.Request) {
	s.certMu.Lock()
	defer s.certMu.Unlock()
	c, err := s.store.GetCertificate(r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, "certificate not found")
		return
	}
	n, err := s.renewCertificate(r.Context(), c)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) handleToggleCertAutoRenew(w http.ResponseWriter, r *http.Request) {
	s.certMu.Lock()
	defer s.certMu.Unlock()
	c, err := s.store.GetCertificate(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "certificate not found")
		return
	}
	certs.Inspect(&c, time.Now())
	if !c.AutoRenew && (c.Untrusted || !canAutoRenew(c)) {
		writeErr(w, 400, "automatic renewal requires HTTP-01 or a server-side Cloudflare token")
		return
	}
	c.AutoRenew = !c.AutoRenew
	if !writeStoreError(w, s.store.SaveCertificate(c)) {
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteCert(w http.ResponseWriter, r *http.Request) {
	s.certMu.Lock()
	defer s.certMu.Unlock()
	id := r.PathValue("id")
	settings, _ := s.store.GetSettings()
	if (settings.PanelCertID != nil && *settings.PanelCertID == id) || (settings.SubCertID != nil && *settings.SubCertID == id) {
		writeErr(w, http.StatusConflict, "certificate is bound to panel or subscription")
		return
	}
	nodes, _ := s.store.ListNodes()
	for _, n := range nodes {
		if n.Credentials.CertID == id {
			writeErr(w, http.StatusConflict, "certificate is bound to node "+n.Remark)
			return
		}
	}
	if !writeStoreError(w, s.store.DeleteCertificate(id)) {
		return
	}
	writeOK(w)
}

func (s *Server) handleListDns(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListDnsUpstreams()
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAddDns(w http.ResponseWriter, r *http.Request) {
	var d model.DnsUpstream
	if err := decodeJSON(r, &d); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid dns json")
		return
	}
	if !s.validOutboundReference(w, d.Detour) {
		return
	}
	if d.ID == "" {
		d.ID = "dns-" + inbound.RandomHex(4)
	}
	if !writeStoreError(w, s.store.SaveDnsUpstream(d)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleToggleDns(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, _ := s.store.ListDnsUpstreams()
	for i := range list {
		if list[i].ID == id {
			list[i].Enabled = !list[i].Enabled
			if !writeStoreError(w, s.store.SaveDnsUpstream(list[i])) {
				return
			}
			if !s.applyCore(w) {
				return
			}
			writeJSON(w, http.StatusOK, list[i])
			return
		}
	}
	writeErr(w, http.StatusNotFound, "dns not found")
}

func (s *Server) handleDeleteDns(w http.ResponseWriter, r *http.Request) {
	if !writeStoreError(w, s.store.DeleteDnsUpstream(r.PathValue("id"))) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleListHosts(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListHostMappings()
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAddHost(w http.ResponseWriter, r *http.Request) {
	var hm model.HostMapping
	if err := decodeJSON(r, &hm); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid host json")
		return
	}
	if hm.ID == "" {
		hm.ID = "hm-" + inbound.RandomHex(4)
	}
	if !writeStoreError(w, s.store.SaveHostMapping(hm)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusCreated, hm)
}

func (s *Server) handleDeleteHost(w http.ResponseWriter, r *http.Request) {
	if !writeStoreError(w, s.store.DeleteHostMapping(r.PathValue("id"))) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleListRuleSets(w http.ResponseWriter, r *http.Request) {
	list, _ := s.coreMgr.RuleSets()
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAddRuleSet(w http.ResponseWriter, r *http.Request) {
	var rs model.RuleSetItem
	if err := decodeJSON(r, &rs); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid ruleset json")
		return
	}
	if rs.ID == "" {
		rs.ID = "rs-" + inbound.RandomHex(4)
	}
	if rs.Format == "" {
		rs.Format = "binary"
	}
	if err := core.ValidateRuleURL(rs.URL); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	rs.Digest, rs.VerifiedAt = "", ""
	rs.Enabled = true
	rs.UpdatedAt = ""
	rs.RuleCount = 0
	if !writeStoreError(w, s.store.SaveRuleSet(rs)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusCreated, rs)
}

func (s *Server) handleUpdateAllRuleSets(w http.ResponseWriter, r *http.Request) {
	list, err := s.coreMgr.RefreshRuleSets(r.Context())
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleDeleteRuleSet(w http.ResponseWriter, r *http.Request) {
	if !writeStoreError(w, s.store.DeleteRuleSet(r.PathValue("id"))) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleListApiKeys(w http.ResponseWriter, r *http.Request) {
	keys, _ := s.store.ListApiKeys()
	writeJSON(w, http.StatusOK, keys)
}

func (s *Server) handleCreateApiKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		Scope     string `json:"scope"`
		ExpiresAt string `json:"expiresAt"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.Scope != "read" && req.Scope != "read-write" {
		writeErr(w, 400, "choose read or read-write")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, 400, "key name required")
		return
	}
	if req.ExpiresAt != "" {
		cfg, err := s.store.GetSettings()
		if err != nil {
			writeErr(w, 500, "settings unavailable")
			return
		}
		d, e := time.ParseInLocation(time.DateOnly, req.ExpiresAt, cfg.LocalTime(time.Now()).Location())
		d = d.AddDate(0, 0, 1)
		if e != nil || !d.After(time.Now()) || d.Year() > 9999 {
			writeErr(w, 400, "invalid key expiration")
			return
		}
		req.ExpiresAt = d.UTC().Format(time.RFC3339)
	}
	meta, secret, err := s.store.CreateExpiringKey(req.Name, req.Scope, req.ExpiresAt)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Create API Key", req.Name, "ok")
	writeJSON(w, http.StatusCreated, map[string]any{"key": meta, "secret": secret})
}

func (s *Server) handleApiKeyState(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Disabled *bool `json:"disabled"`
	}
	if decodeJSON(r, &input) != nil || input.Disabled == nil {
		writeErr(w, 400, "choose key state")
		return
	}
	key, e := s.store.SetKeyDisabled(r.PathValue("id"), *input.Disabled)
	if !writeStoreError(w, e) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Set API key disabled", key.Name+" / "+strconv.FormatBool(key.Disabled), "ok")
	writeJSON(w, 200, key)
}
func (s *Server) handleDeleteApiKey(w http.ResponseWriter, r *http.Request) {
	if !writeStoreError(w, s.store.DeleteApiKey(r.PathValue("id"))) {
		return
	}
	writeOK(w)
}

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request) {
	logs, _ := s.store.ListAuditLogs()
	writeJSON(w, http.StatusOK, logs)
}

func (s *Server) handleClearAuditLogs(w http.ResponseWriter, r *http.Request) {
	_ = s.store.ClearAuditLogs()
	writeOK(w)
}

func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	raw, err := s.store.ExportBackupJSON()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handleImportBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Raw json.RawMessage `json:"raw"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, store.BackupMaxBytes+1024)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&body); err != nil || len(body.Raw) == 0 || decoder.Decode(new(any)) != io.EOF {
		writeErr(w, http.StatusBadRequest, "invalid backup payload")
		return
	}
	if err := s.store.ImportBackupJSON(body.Raw); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.ovpn != nil {
		s.ovpn.StopAll()
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Import Backup JSON", "migration backup", "ok")
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

var settingsWebPathRe = regexp.MustCompile(`^/[a-zA-Z0-9_-]{3,}$`)

func (s *Server) handleSendTestNotify(w http.ResponseWriter, r *http.Request) {
	settings, _ := s.store.GetSettings()
	var override struct {
		TelegramEnabled  *bool  `json:"telegramEnabled"`
		TelegramBotToken string `json:"telegramBotToken"`
		TelegramChatID   string `json:"telegramChatId"`
		WebhookURL       string `json:"webhookUrl"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &override)
		if override.TelegramEnabled != nil {
			settings.TelegramEnabled = *override.TelegramEnabled
		}
		if tok := strings.TrimSpace(override.TelegramBotToken); tok != "" && !strings.Contains(tok, "••••") {
			settings.TelegramBotToken = tok
		}
		if strings.TrimSpace(override.TelegramChatID) != "" {
			settings.TelegramChatID = strings.TrimSpace(override.TelegramChatID)
		}
		if strings.TrimSpace(override.WebhookURL) != "" {
			settings.WebhookURL = strings.TrimSpace(override.WebhookURL)
		}
	}
	hasTg := settings.TelegramEnabled && strings.TrimSpace(settings.TelegramBotToken) != "" && strings.TrimSpace(settings.TelegramChatID) != ""
	if !hasTg && strings.TrimSpace(settings.WebhookURL) == "" {
		writeErr(w, http.StatusBadRequest, "no notification channel configured")
		return
	}
	if err := s.notifier.SendAlert(settings, "Test Notification", "OpenMili-VPN alert channel verified cleanly."); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeOK(w)
}
