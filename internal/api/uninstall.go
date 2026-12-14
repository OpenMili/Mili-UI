package api

import (
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func (s *Server) handleUninstallStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]bool{"available": s.queueUninstall != nil && s.authenticateSession(r) != nil})
}

func (s *Server) handleUninstall(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.queueUninstall == nil {
		writeErr(w, http.StatusNotImplemented, "uninstall is available for managed Linux installations")
		return
	}
	if !s.samePanelOrigin(r) {
		writeErr(w, http.StatusForbidden, "request must come from this panel")
		return
	}
	if contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); contentType != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "send a JSON confirmation")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var confirmation struct {
		Password  string `json:"password"`
		PurgeData bool   `json:"purgeData"`
	}
	if err := decodeJSON(r, &confirmation); err != nil || len(confirmation.Password) == 0 || len(confirmation.Password) > 72 {
		writeErr(w, http.StatusBadRequest, "administrator password is required")
		return
	}

	s.uninstallMu.Lock()
	defer s.uninstallMu.Unlock()
	claims := s.authenticateSession(r)
	if claims == nil {
		writeErr(w, http.StatusUnauthorized, "administrator session required")
		return
	}
	if time.Since(s.uninstallQueuedAt) < time.Minute {
		writeErr(w, http.StatusConflict, "uninstall is already scheduled")
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not load administrator settings")
		return
	}
	client := s.clientIP(r)
	if blocked, _ := s.guard.IsBanned(client, time.Now()); blocked {
		writeErr(w, http.StatusTooManyRequests, "too many password attempts")
		return
	}
	if claims.Sub != settings.AdminUsername || !s.store.VerifyAdminLogin(claims.Sub, confirmation.Password) {
		s.guard.RecordFailure(client, settings.Fail2banThreshold, settings.Fail2banBanMinutes, time.Now())
		s.store.AppendAuditLog(claims.Sub, client, "Confirm Uninstall", "Panel Service", "denied")
		writeErr(w, http.StatusUnauthorized, "incorrect administrator password")
		return
	}
	if err := s.queueUninstall(confirmation.PurgeData); err != nil {
		s.store.AppendAuditLog(claims.Sub, client, "Queue Uninstall", "Panel Service", "failed")
		writeErr(w, http.StatusServiceUnavailable, "could not schedule uninstall; run mili uninstall on the host")
		return
	}
	s.guard.ClearFailures(client)
	s.uninstallQueuedAt = time.Now()
	s.store.AppendAuditLog(claims.Sub, client, "Queue Uninstall", "Panel Service", "ok")
	writeJSON(w, http.StatusAccepted, map[string]bool{"scheduled": true})
}

func (s *Server) samePanelOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	scheme := "http"
	if s.isHTTPS(r) {
		scheme = "https"
	}
	return err == nil && parsed.Scheme == scheme && strings.EqualFold(parsed.Host, r.Host)
}
