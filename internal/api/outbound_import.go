package api

import (
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"net/http"
	"strconv"
	"strings"
)

func (s *Server) handleOutboundPreview(w http.ResponseWriter, r *http.Request) {
	var input struct{ URL string }
	if decodeJSON(r, &input) != nil {
		writeErr(w, 400, "invalid URL")
		return
	}
	data, err := core.FetchPublicList(r.Context(), input.URL, 1<<20)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"content": string(data)})
}
func (s *Server) handleImportOutbounds(w http.ResponseWriter, r *http.Request) {
	var list []model.OutboundItem
	if decodeJSON(r, &list) != nil || len(list) < 1 || len(list) > 100 {
		writeErr(w, 400, "import 1–100 outbounds")
		return
	}
	for i := range list {
		o := &list[i]
		if o.Kind == "urltest" || o.Kind == "wireguard" || strings.TrimSpace(o.Name) == "" || o.DetourTag != "" {
			writeErr(w, 400, "invalid imported outbound")
			return
		}
		o.Source = "custom"
		o.ProviderOrderID = ""
		o.ID = "ob-" + inbound.RandomHex(8)
		o.Status = "unknown"
		o.LatencyMs = nil
		o.Members = nil
		if !s.validateCustomOutbound(w, *o, "") {
			return
		}
	}
	if !writeStoreError(w, s.store.InsertOutbounds(list)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Import outbounds", strconv.Itoa(len(list)), "ok")
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, 201, list)
}
