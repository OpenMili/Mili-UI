package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
)

func (s *Server) handleCreateBatch(w http.ResponseWriter, r *http.Request) {
	var p struct {
		Subscription model.Subscription `json:"subscription"`
		Count        int                `json:"count"`
	}
	if decodeJSON(r, &p) != nil || p.Count < 2 || p.Count > 50 {
		writeErr(w, 400, "batch size must be 2–50")
		return
	}
	s.createSubscriptions(w, r, p.Subscription, p.Count)
}

func (s *Server) createSubscriptions(w http.ResponseWriter, r *http.Request, base model.Subscription, count int) {
	if !s.validOutboundReference(w, optionalOutbound(base.OverrideOutboundTag)) {
		return
	}
	cfg, err := s.store.GetSettings()
	if !writeStoreError(w, err) {
		return
	}
	now := cfg.LocalTime(time.Now())
	base.Name = strings.TrimSpace(base.Name)
	if base.Name == "" {
		writeErr(w, 400, "subscription name required")
		return
	}
	if base.NodeIds == nil {
		base.NodeIds = []string{}
	}
	if base.RuleIds == nil {
		base.RuleIds = []string{}
	}
	base.Enabled, base.PauseReason = true, ""
	base.UsedUpGB, base.UsedDownGB = 0, 0
	if count > 1 {
		base.ID, base.Token, base.CreatedAt = "", "", ""
		base.CyclePolicy.CurrentCycle, base.CyclePolicy.NextResetAt = 1, nil
	}
	if base.CreatedAt == "" {
		base.CreatedAt = now.Format(time.DateOnly)
	}
	items := make([]model.Subscription, count)
	for i := range items {
		item := base
		if count > 1 {
			item.Name = fmt.Sprintf("%s-%02d", base.Name, i+1)
		}
		if item.ID == "" {
			item.ID = "sub-" + inbound.RandomHex(8)
		}
		if item.Token == "" {
			item.Token = inbound.RandomToken("sub_live_", 24)
		}
		if err := item.Validate(now); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		item.Evaluate(cfg.BillingMode, now)
		if count > 1 && !item.Enabled {
			writeErr(w, 400, "batch expiry must not be in the past")
			return
		}
		items[i] = item
	}
	if err := s.store.InsertSubscriptions(items); err != nil {
		switch {
		case errors.Is(err, store.ErrSubscriptionConflict), errors.Is(err, store.ErrSubscriptionName):
			writeErr(w, 409, err.Error())
		case errors.Is(err, store.ErrSubscriptionBinding):
			writeErr(w, 400, err.Error())
		default:
			writeStoreError(w, err)
		}
		return
	}
	if count == 1 {
		s.store.AppendAuditLog("admin", s.clientIP(r), "Create Subscription", base.Name, "ok")
	} else {
		s.store.AppendAuditLog("admin", s.clientIP(r), "Batch create subscriptions", strconv.Itoa(count), "ok")
	}
	if !s.applyCore(w) {
		return
	}
	if count == 1 {
		writeJSON(w, 201, items[0])
		return
	}
	writeJSON(w, 201, items)
}
