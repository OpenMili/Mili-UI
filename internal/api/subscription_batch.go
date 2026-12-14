package api

import (
	"errors"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if hours != 1 && hours != 24 && hours != 168 {
		writeErr(w, 400, "choose 1, 24 or 168 hours")
		return
	}
	rows, err := s.store.History(time.Now(), hours)
	if err != nil {
		writeErr(w, 500, "could not load usage history")
		return
	}
	writeJSON(w, 200, rows)
}
func (s *Server) handleBatchSubscriptions(w http.ResponseWriter, r *http.Request) {
	var p struct {
		IDs        []string `json:"ids"`
		Enabled    *bool    `json:"enabled"`
		Group      *string  `json:"group"`
		ExtendDays int      `json:"extendDays"`
		ResetUsage bool     `json:"resetUsage"`
		Quota      *float64 `json:"quotaPerCycleGB"`
		NodeAction string   `json:"nodeAction"`
		NodeIDs    []string `json:"nodeIds"`
	}
	if decodeJSON(r, &p) != nil || len(p.IDs) == 0 || len(p.IDs) > 1000 {
		writeErr(w, 400, "invalid subscription batch")
		return
	}
	hasChanges := p.Enabled != nil || p.Group != nil || p.ExtendDays != 0 || p.ResetUsage || p.Quota != nil
	if p.NodeAction != "" || p.NodeIDs != nil {
		if hasChanges || len(p.NodeIDs) == 0 || len(p.NodeIDs) > 1000 || (p.NodeAction != "attach" && p.NodeAction != "detach") {
			writeErr(w, 400, "invalid line selection")
			return
		}
		items, changed, err := s.store.ChangeSubscriptionNodes(p.IDs, p.NodeIDs, p.NodeAction)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, 404, "subscription not found")
			} else {
				writeErr(w, 400, err.Error())
			}
			return
		}
		if changed {
			s.store.AppendAuditLog("admin", s.clientIP(r), "Batch "+p.NodeAction+" subscription lines", strconv.Itoa(len(items)), "ok")
			if !s.applyCore(w) {
				return
			}
		}
		writeJSON(w, 200, items)
		return
	}
	if !hasChanges {
		writeErr(w, 400, "invalid subscription batch")
		return
	}
	cfg, err := s.store.GetSettings()
	if !writeStoreError(w, err) {
		return
	}
	now := cfg.LocalTime(time.Now())
	needsApply := false
	items, _, err := s.store.MutateSubscriptions(p.IDs, func(item *model.Subscription) (bool, error) {
		before := item.Enabled
		if p.Group != nil {
			item.Group = strings.TrimSpace(*p.Group)
		}
		if p.Quota != nil {
			item.QuotaPerCycleGB = *p.Quota
		}
		if p.ExtendDays != 0 {
			if e := item.Extend(p.ExtendDays, now); e != nil {
				return false, e
			}
		}
		if p.ResetUsage {
			item.UsedUpGB, item.UsedDownGB = 0, 0
		}
		if p.Enabled != nil {
			item.Enabled = *p.Enabled
			item.PauseReason = ""
		}
		if err := item.Validate(now); err != nil {
			return false, err
		}
		item.Evaluate(cfg.BillingMode, now)
		if p.Enabled != nil && *p.Enabled && !item.Enabled {
			return false, errors.New("renew or reset exhausted subscriptions before enabling")
		}
		needsApply = needsApply || before != item.Enabled
		return true, nil
	})
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, 404, "subscription not found")
		} else {
			writeErr(w, 400, err.Error())
		}
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Batch update subscriptions", strconv.Itoa(len(items)), "ok")
	if needsApply && !s.applyCore(w) {
		return
	}
	writeJSON(w, 200, items)
}
func (s *Server) prepareNode(w http.ResponseWriter, n *model.ProxyNode) bool {
	cfg, err := s.store.GetSettings()
	if err != nil {
		writeErr(w, 500, "settings unavailable")
		return false
	}
	if n.Protocol != "hysteria2" {
		n.SpeedLimitMbps = 0
	}
	if n.SpeedLimitMbps < 0 || n.QuotaPerCycleGB < 0 || n.MaxConcurrentIps < 0 {
		writeErr(w, 400, "invalid node limits")
		return false
	}
	if err := n.CyclePolicy.Prepare(cfg.LocalTime(time.Now())); err != nil {
		writeErr(w, 400, err.Error())
		return false
	}
	return true
}
