package api

import (
	"fmt"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/freenodes/psiphon"
	"github.com/openmili/openmili-vpn/internal/freenodes/riseup"
	"github.com/openmili/openmili-vpn/internal/freenodes/tor"
	"github.com/openmili/openmili-vpn/internal/freenodes/vpngate"
	"github.com/openmili/openmili-vpn/internal/freenodes/warp"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/probe"
	"github.com/openmili/openmili-vpn/internal/routing"
)

func (s *Server) handleGetWarp(w http.ResponseWriter, r *http.Request) {
	cfg, _ := s.store.GetWarp()
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleUpdateWarp(w http.ResponseWriter, r *http.Request) {
	current, _ := s.store.GetWarp()
	var patch model.WarpConfig
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid warp json")
		return
	}
	patch.PrivateKey, patch.Reserved = current.PrivateKey, current.Reserved
	if patch.Mode != "wireguard" && patch.Mode != "" {
		writeErr(w, 400, "only WireGuard mode is supported")
		return
	}
	patch.LatencyMs = nil
	patch.ProbedAt = ""
	if patch.EndpointStack != current.EndpointStack {
		if patch.EndpointStack == "ipv6" {
			patch.Endpoint = "[2606:4700:d0::a29f:c10a]:2408"
		} else {
			patch.Endpoint = "162.159.193.10:2408"
		}
	}
	if patch.Enabled && patch.PrivateKey == "" {
		var err error
		patch, err = warp.Register(patch)
		if err != nil {
			writeErr(w, 502, err.Error())
			return
		}
	}
	if !writeStoreError(w, s.store.SaveWarp(patch)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, patch)
}

func (s *Server) handleScanWarp(w http.ResponseWriter, r *http.Request) {
	cfg, _ := s.store.GetWarp()
	if !cfg.Enabled {
		writeErr(w, 400, "WARP is disabled")
		return
	}
	ms, e := s.coreMgr.ProbeDelay(r.Context(), "free-warp")
	if e != nil {
		cfg.LatencyMs = nil
		_ = s.store.SaveWarp(cfg)
		writeErr(w, 502, e.Error())
		return
	}
	cfg.LatencyMs = &ms
	cfg.ProbedAt = time.Now().UTC().Format(time.RFC3339)
	if !writeStoreError(w, s.store.SaveWarp(cfg)) {
		return
	}
	writeJSON(w, 200, cfg)
}

func (s *Server) handleGetVpnGate(w http.ResponseWriter, r *http.Request) {
	vg, _ := s.store.GetVpnGate()
	writeJSON(w, http.StatusOK, vg)
}

func (s *Server) handleUpdateVpnGate(w http.ResponseWriter, r *http.Request) {
	current, _ := s.store.GetVpnGate()
	var patch model.VpnGatePoolConfig
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid vpngate json")
		return
	}
	if patch.Enabled {
		writeErr(w, 503, "VPNGate requires an isolated OpenVPN bridge, unavailable in this build")
		return
	}
	// Catalog entries and bridge ports are owned by the server.
	patch.Nodes, patch.Fetched, patch.LastSyncedAt = current.Nodes, current.Fetched, current.LastSyncedAt
	if !patch.Enabled {
		for i := range patch.Nodes {
			if patch.Nodes[i].Active {
				s.ovpn.StopBridge(patch.Nodes[i].ID)
			}
			patch.Nodes[i].Active, patch.Nodes[i].BridgePort = false, nil
		}
	}
	if !writeStoreError(w, s.store.SaveVpnGate(patch)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, patch)
}

func (s *Server) handleFetchVpnGate(w http.ResponseWriter, r *http.Request) {
	vg, _ := s.store.GetVpnGate()
	nodes, _ := vpngate.FetchCatalog(vg.Nodes)
	now := time.Now().Format("15:04:05")
	vg.Fetched, vg.LastSyncedAt, vg.Nodes = true, &now, nodes
	if !writeStoreError(w, s.store.SaveVpnGate(vg)) {
		return
	}
	writeJSON(w, http.StatusOK, vg)
}

func (s *Server) handleToggleVpnGateNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	vg, _ := s.store.GetVpnGate()
	found := false
	for i := range vg.Nodes {
		if vg.Nodes[i].ID != id {
			continue
		}
		found = true
		if vg.Nodes[i].Active {
			s.ovpn.StopBridge(id)
			vg.Nodes[i].Active, vg.Nodes[i].BridgePort = false, nil
		} else {
			port, err := s.ovpn.StartBridge(id, fmt.Sprintf("%s:%d", vg.Nodes[i].IP, vg.Nodes[i].Port), vg.Nodes[i].OvpnConfig, vg.IsolationMode)
			if err != nil {
				writeErr(w, http.StatusServiceUnavailable, err.Error())
				return
			}
			vg.Enabled, vg.Nodes[i].Active, vg.Nodes[i].BridgePort = true, true, &port
		}
		break
	}
	if !found {
		writeErr(w, http.StatusNotFound, "vpngate node not found")
		return
	}
	if !writeStoreError(w, s.store.SaveVpnGate(vg)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, vg)
}

func (s *Server) handleToggleAuxFree(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	items, _ := s.store.GetAuxFreeNodes()
	for i := range items {
		if items[i].ID != id {
			continue
		}
		if !items[i].Enabled {
			switch id {
			case "psiphon":
				psiphon.ValidateCountry(&items[i], items[i].ExitCountry, items[i].CountryCode)
			case "tor":
				tor.ConfigureNativeTor(&items[i])
			case "riseup":
				riseup.PrepareRiseupBridge(&items[i])
			}
			ms, ok := probe.DialLatencyMs(items[i].LocalSocksAddr, 600*time.Millisecond)
			if !ok {
				writeErr(w, http.StatusBadRequest, fmt.Sprintf("local SOCKS5 bridge %s not reachable (start %s daemon first)", items[i].LocalSocksAddr, items[i].Name))
				return
			}
			items[i].Enabled = true
			items[i].LatencyMs = &ms
		} else {
			items[i].Enabled = false
			items[i].LatencyMs = nil
		}
	}
	if !writeStoreError(w, s.store.SaveAuxFreeNodes(items)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSetAuxFreeCountry(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		CountryLabel string `json:"countryLabel"`
		CountryCode  string `json:"countryCode"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid payload")
		return
	}
	items, _ := s.store.GetAuxFreeNodes()
	for i := range items {
		if items[i].ID == id {
			items[i].ExitCountry, items[i].CountryCode = req.CountryLabel, req.CountryCode
		}
	}
	if !writeStoreError(w, s.store.SaveAuxFreeNodes(items)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleListOutbounds(w http.ResponseWriter, r *http.Request) {
	obs, _ := s.store.ListOutbounds()
	writeJSON(w, http.StatusOK, obs)
}

func (s *Server) handleAddOutbound(w http.ResponseWriter, r *http.Request) {
	var ob model.OutboundItem
	if err := decodeJSON(r, &ob); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid outbound json")
		return
	}
	if !s.validateCustomOutbound(w, ob, "") {
		return
	}
	ob.ID = "ob-" + inbound.RandomHex(8)
	ob.Source, ob.ProviderOrderID = "custom", ""
	ob.Status, ob.LatencyMs, ob.ProbedAt = "unknown", nil, ""
	if !writeStoreError(w, s.store.SaveOutbound(ob)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Create Outbound", ob.Tag, "ok")
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusCreated, ob)
}

func (s *Server) handleUpdateOutbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	obs, _ := s.store.ListOutbounds()
	var existing *model.OutboundItem
	for i := range obs {
		if obs[i].ID == id {
			existing = &obs[i]
			break
		}
	}
	if existing == nil {
		writeErr(w, http.StatusNotFound, "outbound not found")
		return
	}
	if existing.Source != "custom" {
		writeErr(w, http.StatusBadRequest, "only custom outbounds can be edited")
		return
	}
	var patch model.OutboundItem
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid outbound json")
		return
	}
	if patch.Tag != existing.Tag {
		writeErr(w, 409, "outbound tag is immutable, edit its display name instead")
		return
	}
	if !s.validateCustomOutbound(w, patch, id) {
		return
	}
	patch.ID, patch.Source, patch.ProviderOrderID = id, existing.Source, ""
	if patch.Status == "" {
		patch.Status = existing.Status
	}
	patch.ProbedAt = existing.ProbedAt
	if patch.Server != existing.Server || patch.Kind != existing.Kind || patch.DetourTag != existing.DetourTag || !slices.Equal(patch.Members, existing.Members) {
		patch.LatencyMs, patch.Status, patch.ProbedAt = nil, "unknown", ""
	} else if patch.LatencyMs == nil {
		patch.LatencyMs, patch.Status = existing.LatencyMs, existing.Status
	}
	if !writeStoreError(w, s.store.SaveOutbound(patch)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Update Outbound", patch.Tag, "ok")
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, patch)
}

func (s *Server) validateCustomOutbound(w http.ResponseWriter, ob model.OutboundItem, id string) bool {
	switch {
	case strings.TrimSpace(ob.Tag) == "" || ob.Tag != strings.TrimSpace(ob.Tag),
		ob.Tag == "direct" || ob.Tag == "block" || strings.HasPrefix(ob.Tag, routing.AutoPrefix),
		strings.HasPrefix(ob.Tag, "free-"), strings.HasPrefix(ob.Tag, "vpngate-"), strings.HasPrefix(ob.Tag, "res-"):
		writeErr(w, http.StatusBadRequest, "invalid or reserved outbound tag")
		return false
	}
	existing, err := s.store.ListOutbounds()
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, "could not validate outbound")
		return false
	}
	if ob.Kind == "urltest" {
		if len(ob.Members) < 2 || len(ob.Members) > 64 || ob.DetourTag != "" {
			writeErr(w, 400, "choose 2–64 distinct outbounds")
			return false
		}
		seen := map[string]bool{}
		for _, tag := range ob.Members {
			if tag == "" || tag == "block" || tag == "direct" || tag == ob.Tag || seen[tag] {
				writeErr(w, 400, "invalid group member")
				return false
			}
			seen[tag] = true
			if !s.validOutboundReference(w, tag) {
				return false
			}
		}
		for _, item := range existing {
			if item.Kind == "urltest" && seen[item.Tag] || item.DetourTag == ob.Tag || slices.Contains(item.Members, ob.Tag) {
				writeErr(w, 400, "nested groups and group detours are not supported")
				return false
			}
		}
	} else {
		if !slices.Contains([]string{"socks5", "http", "vless", "trojan", "wireguard", "hysteria2"}, ob.Kind) {
			writeErr(w, 400, "unsupported outbound kind")
			return false
		}
		host, port, err := net.SplitHostPort(ob.Server)
		num, e := strconv.Atoi(port)
		if err != nil || e != nil || host == "" || num < 1 || num > 65535 {
			writeErr(w, 400, "invalid server address")
			return false
		}
		for _, item := range existing {
			if item.Kind == "urltest" && item.Tag == ob.DetourTag {
				writeErr(w, 400, "group cannot be a detour")
				return false
			}
		}
	}
	for _, item := range existing {
		if item.Tag == ob.Tag && item.ID != id {
			writeErr(w, http.StatusConflict, "outbound tag already exists")
			return false
		}
		if item.ID == id && item.Tag == ob.Tag && item.DetourTag == ob.DetourTag {
			return true
		}
	}
	if ob.DetourTag == ob.Tag {
		writeErr(w, http.StatusBadRequest, "outbound cannot use itself as a detour")
		return false
	}
	for tag, visited := ob.DetourTag, map[string]bool{ob.Tag: true}; tag != "" && tag != "direct" && tag != "block"; {
		if visited[tag] {
			writeErr(w, http.StatusBadRequest, "outbound detour cycle")
			return false
		}
		visited[tag] = true
		next := ""
		for _, item := range existing {
			if item.Tag == tag {
				next = item.DetourTag
				break
			}
		}
		tag = next
	}
	return s.validOutboundReference(w, ob.DetourTag)
}

func (s *Server) handleDeleteOutbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	obs, _ := s.store.ListOutbounds()
	var removedTag string
	for _, ob := range obs {
		if ob.ID == id {
			if ob.Source == "system" {
				writeErr(w, http.StatusBadRequest, "cannot delete system direct/block outbound")
				return
			}
			removedTag = ob.Tag
			break
		}
	}
	if removedTag == "" {
		writeErr(w, http.StatusNotFound, "outbound not found")
		return
	}
	// Keep existing references intact so they remain blocked until explicitly rebound.
	if err := s.store.DeleteOutbound(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "delete outbound failed")
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleProbeOutbounds(w http.ResponseWriter, r *http.Request) {
	obs, _ := s.store.ListOutbounds()
	probed, err := s.coreMgr.ProbeOutbounds(r.Context(), obs)
	if err != nil {
		writeErr(w, 503, err.Error())
		return
	}
	for _, ob := range probed {
		if !writeStoreError(w, s.store.UpdateProbe(ob)) {
			return
		}
	}
	writeJSON(w, http.StatusOK, probed)
}
