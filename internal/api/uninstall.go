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
	writeJSON(w, http.StatusOK, map[string]bool{"available": !s.cfg.DevNoAuth && s.queueUninstall != nil && s.authenticateSession(r) != nil})
}

func (s *Server) handleUninstall(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if s.queueUninstall == nil {
		writeErr(w, http.StatusNotImplemented, "uninstall is available for managed Linux installations")
		return
	}
	if r.Header.Get("Origin") == "" || !s.samePanelOrigin(r) {
		writeErr(w, http.StatusForbidden, "request must come from this panel")
		return
	}
	if contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); contentType != "application/json" {
		writeErr(w, http.StatusUnsupportedMediaType, "send a JSON confirmation")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var confirmation struct {
		Confirm   bool   `json:"confirm"`
		PurgeData bool   `json:"purgeData"`
		Erase     string `json:"erase"`
	}
	if err := decodeJSON(r, &confirmation); err != nil || !confirmation.Confirm || (confirmation.PurgeData && confirmation.Erase != "DELETE") {
		writeErr(w, http.StatusBadRequest, "explicit uninstall confirmation required")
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
	if claims.Sub != settings.AdminUsername || s.cfg.DevNoAuth {
		s.store.AppendAuditLog(claims.Sub, client, "Confirm Uninstall", "Panel Service", "denied")
		writeErr(w, http.StatusForbidden, "active administrator session required")
		return
	}
	if err := s.queueUninstall(confirmation.PurgeData); err != nil {
		s.store.AppendAuditLog(claims.Sub, client, "Queue Uninstall", "Panel Service", "failed")
		writeErr(w, http.StatusServiceUnavailable, "could not schedule uninstall; run mili uninstall on the host")
		return
	}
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
