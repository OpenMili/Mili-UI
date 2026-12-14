package api

import (
	"net/http"
	"slices"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) { s.saveRule(w, r, true) }
func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) { s.saveRule(w, r, false) }

func (s *Server) validRuleExit(w http.ResponseWriter, r model.RoutingRule) bool {
	if len(r.OutboundTags) == 0 {
		return s.validOutboundReference(w, r.OutboundTag)
	}
	types, err := s.coreMgr.RouteOutboundTypes()
	if err != nil {
		writeErr(w, 503, "could not validate outbound reference")
		return false
	}
	if !routing.ExitsAvailable(r, types) {
		writeErr(w, 400, "outbound unavailable")
		return false
	}
	return true
}

func (s *Server) saveRule(w http.ResponseWriter, r *http.Request, create bool) {
	var rule model.RoutingRule
	if decodeJSON(r, &rule) != nil {
		writeErr(w, 400, "invalid rule json")
		return
	}
	if err := routing.Normalize(&rule); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if !create {
		rule.ID = r.PathValue("id")
	} else if rule.ID == "" {
		rule.ID = "rule-" + inbound.RandomHex(8)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := s.store.ListRoutingRules()
	if !writeStoreError(w, err) {
		return
	}
	i := slices.IndexFunc(rules, func(x model.RoutingRule) bool { return x.ID == rule.ID })
	apply, status, action := rule.Enabled, http.StatusCreated, "Create Rule"
	checkOutbound := true
	if create {
		if i >= 0 {
			writeErr(w, 409, "rule already exists")
			return
		}
		rule.Priority, rule.HitCount, rule.AfterDefaults = 1, 0, 0
		if len(rules) > 0 {
			last := rules[len(rules)-1]
			rule.Priority = last.Priority + 1
			rule.AfterDefaults = last.AfterDefaults
		}
	} else {
		if i < 0 {
			writeErr(w, 404, "rule not found")
			return
		}
		prev := rules[i]
		status, action = http.StatusOK, "Update Rule"
		rule.Priority, rule.HitCount, rule.AfterDefaults = prev.Priority, prev.HitCount, prev.AfterDefaults
		apply = apply || prev.Enabled
		checkOutbound = rule.Enabled || prev.OutboundTag != rule.OutboundTag || !slices.Equal(rule.OutboundTags, prev.OutboundTags)
	}
	if checkOutbound && !s.validRuleExit(w, rule) {
		return
	}
	if !writeStoreError(w, s.store.SaveRoutingRule(rule)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), action, rule.Name, "ok")
	if apply && !s.applyCore(w) {
		return
	}
	writeJSON(w, status, rule)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := s.store.ListRoutingRules()
	if !writeStoreError(w, err) {
		return
	}
	for _, rule := range rules {
		if rule.ID != r.PathValue("id") {
			continue
		}
		if !writeStoreError(w, s.store.DeleteRoutingRule(rule.ID)) {
			return
		}
		s.store.AppendAuditLog("admin", s.clientIP(r), "Delete Rule", rule.Name, "ok")
		if rule.Enabled && !s.applyCore(w) {
			return
		}
		writeOK(w)
		return
	}
	writeErr(w, 404, "rule not found")
}

func (s *Server) handleToggleRule(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := s.store.ListRoutingRules()
	if !writeStoreError(w, err) {
		return
	}
	for _, rule := range rules {
		if rule.ID != r.PathValue("id") {
			continue
		}
		rule.Enabled = !rule.Enabled
		if rule.Enabled {
			if err := routing.Normalize(&rule); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			if !s.validRuleExit(w, rule) {
				return
			}
		}
		if !writeStoreError(w, s.store.SaveRoutingRule(rule)) || !s.applyCore(w) {
			return
		}
		writeJSON(w, 200, rule)
		return
	}
	writeErr(w, 404, "rule not found")
}

func (s *Server) handleMoveRule(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Direction string `json:"direction"`
		TargetID  string `json:"targetId"`
	}
	if decodeJSON(r, &input) != nil || (input.Direction == "") == (input.TargetID == "") {
		writeErr(w, 400, "expected direction or targetId")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := s.store.ListRoutingRules()
	if !writeStoreError(w, err) {
		return
	}
	find := func(id string) int {
		return slices.IndexFunc(rules, func(x model.RoutingRule) bool { return x.ID == id })
	}
	from := find(r.PathValue("id"))
	if from < 0 {
		writeErr(w, 404, "rule not found")
		return
	}
	to := from
	switch input.Direction {
	case "up":
		to = max(0, from-1)
	case "down":
		to = min(len(rules)-1, from+1)
	case "top":
		to = 0
	case "":
		to = find(input.TargetID)
		if to < 0 {
			writeErr(w, 404, "destination not found")
			return
		}
	default:
		writeErr(w, 400, "invalid direction")
		return
	}
	moved := rules[from]
	moved.AfterDefaults = rules[to].AfterDefaults
	if to == 0 && (input.Direction == "top" || input.Direction == "up" || from != to) {
		moved.AfterDefaults = 0
	}
	if from == to && moved.AfterDefaults == rules[from].AfterDefaults {
		writeJSON(w, 200, rules)
		return
	}
	if from < to {
		copy(rules[from:to], rules[from+1:to+1])
	} else {
		copy(rules[to+1:from+1], rules[to:from])
	}
	rules[to] = moved
	for i := range rules {
		rules[i].Priority = i + 1
	}
	if !writeStoreError(w, s.store.SaveRoutingPriorities(rules)) {
		return
	}
	if moved.Enabled && !s.applyCore(w) {
		return
	}
	writeJSON(w, 200, rules)
}

func (s *Server) handleResetRules(w http.ResponseWriter, r *http.Request) {
	if !s.samePanelOrigin(r) {
		writeErr(w, 403, "invalid origin")
		return
	}
	var input struct {
		Confirm bool `json:"confirm"`
	}
	if decodeJSON(r, &input) != nil || !input.Confirm {
		writeErr(w, 400, "confirmation required")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rules, err := s.store.ResetRoutingRules()
	if !writeStoreError(w, err) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Restore default routing rules", "routing", "ok")
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, 200, rules)
}
