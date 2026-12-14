package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
	"github.com/openmili/openmili-vpn/internal/store"
)

func (s *Server) handleBatchRules(w http.ResponseWriter, r *http.Request) {
	if !s.samePanelOrigin(r) {
		writeErr(w, 403, "invalid origin")
		return
	}
	var input store.RouteBatch
	if decodeJSON(r, &input) != nil {
		writeErr(w, 400, "invalid rule batch")
		return
	}
	input.OutboundTag = strings.TrimSpace(input.OutboundTag)
	exit := model.RoutingRule{OutboundTag: input.OutboundTag, OutboundTags: input.OutboundTags}
	if err := routing.SetExits(&exit); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	input.OutboundTag = exit.OutboundTag
	switch input.Action {
	case "create":
		if len(input.Rules) < 1 || len(input.Rules) > 64 || len(input.IDs) > 0 || input.Confirm || input.OutboundTag != "" {
			writeErr(w, 400, "invalid rule batch")
			return
		}
		for i := range input.Rules {
			input.Rules[i].ID = "rule-" + inbound.RandomHex(8)
		}
	case "enable", "disable", "outbound", "delete":
		if len(input.IDs) < 1 || len(input.IDs) > 5000 || len(input.Rules) > 0 || (input.Action == "outbound") != (input.OutboundTag != "") || (input.Action == "delete") != input.Confirm {
			writeErr(w, 400, "invalid rule selection")
			return
		}
	default:
		writeErr(w, 400, "invalid rule action")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var available map[string]string
	var err error
	if input.Action != "disable" && input.Action != "delete" {
		available, err = s.coreMgr.RouteOutboundTypes()
		if err != nil {
			writeErr(w, 503, "could not validate outbound reference")
			return
		}
		if input.Action == "outbound" && !routing.ExitsAvailable(exit, available) {
			writeErr(w, 400, store.ErrRouteOutbound.Error())
			return
		}
	}
	result, err := s.store.ApplyRouteBatch(input, available)
	if errors.Is(err, store.ErrRouteSelection) || errors.Is(err, store.ErrRouteOutbound) || errors.Is(err, store.ErrRouteBinding) {
		writeErr(w, 400, err.Error())
		return
	}
	if !writeStoreError(w, err) {
		return
	}
	if result.Changed > 0 {
		s.store.AppendAuditLog("admin", s.clientIP(r), "Batch rules: "+input.Action, strconv.Itoa(result.Changed), "ok")
	}
	if result.Apply && !s.applyCore(w) {
		return
	}
	writeJSON(w, 200, result)
}
