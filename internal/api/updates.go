package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"

	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/updates"
)

// Do not put release requests on the startup or dashboard request path.
func (s *Server) RunUpdateChecks(ctx context.Context) { s.releases.Run(ctx) }
func (s *Server) handleUpdates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	report := s.releases.Snapshot()
	if r.Method == http.MethodPost {
		report = s.releases.Check(r.Context(), true)
	}
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, 500, "settings unavailable")
		return
	}
	target, ok := updates.CoreTarget(settings.CoreUpdateTarget)
	if !ok {
		target = "keep"
	}
	docker := ""
	if os.Getenv("MILI_CONTAINER") == "1" {
		docker = "external"
		if os.Getenv("MILI_HOST_MENU") == "1" {
			docker = "managed"
		}
	}
	managed := s.queueUninstall != nil
	bundled := false
	if managed {
		if exe, err := os.Executable(); err == nil {
			dir := filepath.Dir(exe)
			_, err = os.Stat(filepath.Join(dir, ".mili-bundled-core"))
			bundled = err == nil && filepath.Clean(s.cfg.SingBoxBin) == filepath.Join(dir, "sing-box")
		}
	}
	writeJSON(w, 200, struct {
		updates.Report
		Edition    string `json:"edition"`
		Docker     string `json:"docker,omitempty"`
		Managed    bool   `json:"managed"`
		Bundled    bool   `json:"bundledCore"`
		CoreTarget string `json:"coreTarget"`
	}{report, edition.Name, docker, managed, bundled, target})
}

func (s *Server) handleUpdateDownloads(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, 500, "settings unavailable")
		return
	}
	data := s.releases.Downloads(r.Context(), settings.CoreUpdateTarget)
	data.Mirror = updates.DownloadMirror(s.cfg.ConfigFile)
	writeJSON(w, 200, data)
}

func (s *Server) handleCoreVersions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, s.releases.CoreVersions(r.Context()))
}

// This saves a preference only. Downloads, validation and replacement remain
// local to the installer and are never triggered by a request to the panel.
func (s *Server) handleCoreTarget(w http.ResponseWriter, r *http.Request) {
	if !s.samePanelOrigin(r) {
		writeErr(w, http.StatusForbidden, "invalid origin")
		return
	}
	var input struct {
		Target string `json:"target"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if decodeJSON(r, &input) != nil || input.Target == "" {
		writeErr(w, 400, "invalid")
		return
	}
	target, ok := updates.CoreTarget(input.Target)
	if !ok {
		writeErr(w, 400, "invalid")
		return
	}
	if problem := s.releases.VerifyTarget(r.Context(), target); problem != "" {
		status := http.StatusBadGateway
		switch problem {
		case "limited":
			status = http.StatusTooManyRequests
		case "invalid", "unpublished":
			status = http.StatusUnprocessableEntity
		}
		writeErr(w, status, problem)
		return
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	settings, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, 500, "settings unavailable")
		return
	}
	settings.CoreUpdateTarget = target
	if !writeStoreError(w, s.store.SaveSettings(settings)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Set sing-box update target", target, "ok")
	writeJSON(w, 200, map[string]string{"target": target})
}
