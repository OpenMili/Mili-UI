package api

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/sub"
)

func (s *Server) resolveShareHostForStack(ipStack string) string {
	settings, _ := s.store.GetSettings()
	host := s.coreMgr.CollectHostStatus()
	customV4 := strings.TrimSpace(settings.CustomShareHost)
	effectiveV6 := strings.Trim(strings.TrimSpace(settings.CustomShareHostV6), "[]")
	if effectiveV6 == "" {
		effectiveV6 = host.PublicIPv6
	}
	if (ipStack == "v6" || settings.DefaultShareAddress == "ipv6") && ipStack != "v4" && settings.IPv6Enabled && effectiveV6 != "" {
		return effectiveV6
	}
	if customV4 != "" {
		return customV4
	}
	if settings.DefaultShareAddress == "domain" && host.Hostname != "" {
		return host.Hostname
	}
	return host.PublicIPv4
}

func (s *Server) resolveShareHost() string { return s.resolveShareHostForStack("dual") }

func (s *Server) usedPortSet(excludeID string) map[int]bool {
	nodes, _ := s.store.ListNodes()
	// Reserve the panel and local core API even before a user creates a node.
	used := make(map[int]bool, len(nodes)+3)
	used[s.cfg.ClashAPIPort] = true
	for _, addr := range []string{s.cfg.Listen, s.cfg.TLSListen} {
		if _, raw, err := net.SplitHostPort(addr); err == nil {
			if port, err := strconv.Atoi(raw); err == nil && port > 0 {
				used[port] = true
			}
		}
	}
	for _, n := range nodes {
		if n.ID != excludeID {
			used[n.Port] = true
		}
	}
	return used
}

func (s *Server) handleRandomFreePort(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]int{"port": inbound.RandomFreePort(s.usedPortSet(""))})
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.store.ListNodes()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	subs, err := s.store.ListSubscriptions()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load subscriptions failed")
		return
	}
	s.refreshNodeShareURIs(nodes, subs)
	writeJSON(w, http.StatusOK, nodes)
}

func (s *Server) refreshNodeShareURIs(nodes []model.ProxyNode, subs []model.Subscription) {
	hosts := make(map[string]string)
	for i, node := range nodes {
		if node.Protocol != "shadowsocks-2022" {
			continue
		}
		host, ok := hosts[node.IPStack]
		if !ok {
			host = s.resolveShareHostForStack(node.IPStack)
			hosts[node.IPStack] = host
		}
		nodes[i].ShareURI = inbound.BuildShareURI(host, node.Protocol, node.Port, node.Remark, inbound.NodeShareCredentials(node, subs))
	}
}

func (s *Server) writeNode(w http.ResponseWriter, code int, node model.ProxyNode) {
	if node.Protocol != "shadowsocks-2022" {
		writeJSON(w, code, node)
		return
	}
	subs, err := s.store.ListSubscriptions()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load subscriptions failed")
		return
	}
	nodes := []model.ProxyNode{node}
	s.refreshNodeShareURIs(nodes, subs)
	writeJSON(w, code, nodes[0])
}

func wipeSecrets(c *model.NodeCredentials) {
	c.UUID, c.Password, c.PrivateKey, c.PublicKey, c.ShortID = "", "", "", "", ""
}

func (s *Server) syncFirewallPort(port int, allow bool) {
	if runtime.GOOS != "linux" || port < 1 || port > 65535 || s.coreMgr.ApplyStatus() != "applied" {
		return
	}
	settings, err := s.store.GetSettings()
	if err != nil || !settings.AutoFirewallSync || s.coreMgr.CollectHostStatus().InContainer {
		return
	}
	ps := strconv.Itoa(port)
	switch settings.FirewallBackend {
	case "firewalld":
		if _, err := exec.LookPath("firewall-cmd"); err == nil {
			op := "--add-port="
			if !allow {
				op = "--remove-port="
			}
			_ = exec.Command("firewall-cmd", "--permanent", op+ps+"/tcp").Run()
			_ = exec.Command("firewall-cmd", "--reload").Run()
		}
	default:
		if _, err := exec.LookPath("ufw"); err == nil {
			if allow {
				_ = exec.Command("ufw", "allow", ps).Run()
			} else {
				_ = exec.Command("ufw", "delete", "allow", ps).Run()
			}
		}
	}
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var node model.ProxyNode
	if err := decodeJSON(r, &node); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid node json")
		return
	}
	if !s.prepareNode(w, &node) || !s.validOutboundReference(w, node.OutboundTag) {
		return
	}
	if node.Port < 0 || node.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "port must be 1-65535")
		return
	}
	s.mu.Lock()
	used := s.usedPortSet("")
	if node.Port > 0 && used[node.Port] {
		s.mu.Unlock()
		writeErr(w, http.StatusConflict, fmt.Sprintf("port %d is already in use", node.Port))
		return
	}
	if node.ID == "" {
		node.ID = "node-" + inbound.RandomHex(4)
	}
	node.Enabled = true
	node.PauseReason = ""
	if node.CyclePolicy.CurrentCycle == 0 {
		node.CyclePolicy.CurrentCycle = 1
	}
	if err := inbound.FillNodeDefaults(&node, s.resolveShareHostForStack(node.IPStack), used); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if existingNodes, _ := s.store.ListNodes(); len(existingNodes) > 0 {
		for _, ex := range existingNodes {
			if ex.Tag == node.Tag {
				node.Tag = fmt.Sprintf("%s-%s", node.Tag, inbound.RandomHex(2))
				break
			}
		}
	}
	if err := s.store.SaveNode(node); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Unlock()
	if len(node.RuleIds) > 0 {
		if !writeStoreError(w, s.store.SaveRuleTargetBindings("node", node.ID, node.RuleIds)) {
			return
		}
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Create Node", node.Remark, "ok")
	if !s.applyCore(w) {
		return
	}
	s.syncFirewallPort(node.Port, true)
	s.writeNode(w, http.StatusCreated, node)
}

func (s *Server) handleUpdateNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var patch model.ProxyNode
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid node json")
		return
	}
	if patch.Port < 0 || patch.Port > 65535 {
		writeErr(w, http.StatusBadRequest, "port must be 1-65535")
		return
	}
	s.mu.Lock()
	existing, err := s.store.GetNode(id)
	if err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusNotFound, "node not found")
		return
	}
	if patch.OutboundTag != existing.OutboundTag && !s.validOutboundReference(w, patch.OutboundTag) {
		s.mu.Unlock()
		return
	}
	used := s.usedPortSet(id)
	if patch.Port > 0 && used[patch.Port] {
		s.mu.Unlock()
		writeErr(w, http.StatusConflict, fmt.Sprintf("port %d is already in use", patch.Port))
		return
	}
	if !s.prepareNode(w, &patch) {
		s.mu.Unlock()
		return
	}
	patch.PauseReason = existing.PauseReason
	if patch.Enabled != existing.Enabled {
		patch.PauseReason = ""
	}
	patch.ID, patch.UsedUpGB, patch.UsedDownGB, patch.ActiveClients = id, existing.UsedUpGB, existing.UsedDownGB, existing.ActiveClients
	if patch.Tag == "" {
		patch.Tag = existing.Tag
	}
	if patch.Credentials.PrivateKey == "" && existing.Protocol == patch.Protocol {
		patch.Credentials.PrivateKey = existing.Credentials.PrivateKey
	}
	if err := inbound.FillNodeDefaults(&patch, s.resolveShareHostForStack(patch.IPStack), used); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.store.SaveNode(patch); err != nil {
		s.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Unlock()
	if !writeStoreError(w, s.store.SaveRuleTargetBindings("node", id, patch.RuleIds)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Update Node", patch.Remark, "ok")
	if !s.applyCore(w) {
		return
	}
	if patch.Port != existing.Port {
		s.syncFirewallPort(existing.Port, false)
		s.syncFirewallPort(patch.Port, true)
	}
	s.writeNode(w, http.StatusOK, patch)
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetNode(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "node not found")
		return
	}
	if err := s.store.DeleteNode(id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !writeStoreError(w, s.store.SaveRuleTargetBindings("node", id, nil)) {
		return
	}
	subs, _ := s.store.ListSubscriptions()
	for _, sb := range subs {
		filtered, changed := make([]string, 0, len(sb.NodeIds)), false
		for _, nid := range sb.NodeIds {
			if nid == id {
				changed = true
			} else {
				filtered = append(filtered, nid)
			}
		}
		if changed {
			sb.NodeIds = filtered
			if !writeStoreError(w, s.store.SaveSubscription(sb)) {
				return
			}
		}
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Delete Node", existing.Remark, "ok")
	if !s.applyCore(w) {
		return
	}
	s.syncFirewallPort(existing.Port, false)
	writeOK(w)
}

func (s *Server) handleBatchNodes(w http.ResponseWriter, r *http.Request) {
	var patch struct {
		IDs         []string
		Enabled     *bool
		OutboundTag *string
	}
	if err := decodeJSON(r, &patch); err != nil || len(patch.IDs) == 0 || len(patch.IDs) > 5000 || (patch.Enabled == nil && patch.OutboundTag == nil) {
		writeErr(w, http.StatusBadRequest, "select 1-5000 nodes and a change")
		return
	}
	seen := make(map[string]bool, len(patch.IDs))
	for _, id := range patch.IDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			writeErr(w, http.StatusBadRequest, "empty or duplicate node ID")
			return
		}
		seen[id] = true
	}
	if patch.OutboundTag != nil {
		*patch.OutboundTag = strings.TrimSpace(*patch.OutboundTag)
		if *patch.OutboundTag == "" {
			writeErr(w, http.StatusBadRequest, "missing outbound")
			return
		}
		if !s.validOutboundReference(w, *patch.OutboundTag) {
			return
		}
	}
	subs, err := s.store.ListSubscriptions()
	if !writeStoreError(w, err) {
		return
	}
	nodes, changed, err := s.store.MutateNodes(patch.IDs, func(n *model.ProxyNode) bool {
		oldEnabled, oldTag, oldPause := n.Enabled, n.OutboundTag, n.PauseReason
		if patch.Enabled != nil {
			n.Enabled = *patch.Enabled
			n.PauseReason = ""
		}
		if patch.OutboundTag != nil {
			n.OutboundTag = *patch.OutboundTag
		}
		return oldEnabled != n.Enabled || oldTag != n.OutboundTag || oldPause != n.PauseReason
	})
	if !writeStoreError(w, err) {
		return
	}
	if changed {
		s.store.AppendAuditLog("admin", s.clientIP(r), "Batch Update Nodes", strconv.Itoa(len(nodes)), "ok")
		if !s.applyCore(w) {
			return
		}
	}
	s.refreshNodeShareURIs(nodes, subs)
	for i := range nodes {
		nodes[i].Credentials.PrivateKey = ""
	}
	writeJSON(w, http.StatusOK, nodes)
}

func (s *Server) handleToggleNode(w http.ResponseWriter, r *http.Request) {
	node, _, err := s.store.MutateNode(r.PathValue("id"), func(node *model.ProxyNode) bool {
		node.Enabled = !node.Enabled
		node.PauseReason = ""
		return true
	})
	if !writeStoreError(w, err) || !s.applyCore(w) {
		return
	}
	s.writeNode(w, http.StatusOK, node)
}

func (s *Server) handleCloneNode(w http.ResponseWriter, r *http.Request) {
	src, err := s.store.GetNode(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "node not found")
		return
	}
	used := s.usedPortSet("")
	newPort := inbound.RandomFreePort(used)
	cloned := src
	cloned.ID = "node-" + inbound.RandomHex(4)
	cloned.Remark = src.Remark + "-copy"
	cloned.Tag = fmt.Sprintf("%s-%d", strings.Split(src.Protocol, "-")[0], newPort)
	cloned.Port, cloned.UsedUpGB, cloned.UsedDownGB, cloned.ActiveClients = newPort, 0, 0, 0
	wipeSecrets(&cloned.Credentials)
	if err := inbound.FillNodeDefaults(&cloned, s.resolveShareHostForStack(cloned.IPStack), used); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !writeStoreError(w, s.store.SaveNode(cloned)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusCreated, cloned)
}

func (s *Server) handleResetNodeTraffic(w http.ResponseWriter, r *http.Request) {
	resumed := false
	node, _, err := s.store.MutateNode(r.PathValue("id"), func(node *model.ProxyNode) bool {
		node.UsedUpGB, node.UsedDownGB = 0, 0
		if node.PauseReason == "quota" {
			resumed = true
			node.PauseReason = ""
			node.Enabled = true
		}
		return true
	})
	if !writeStoreError(w, err) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Reset Node Traffic", node.Tag, "ok")
	if resumed && !s.applyCore(w) {
		return
	}
	s.writeNode(w, http.StatusOK, node)
}

func (s *Server) handleResetNodeCredentials(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	node, err := s.store.GetNode(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "node not found")
		return
	}
	var opts struct {
		ResetPort bool `json:"resetPort"`
		ResetSNI  bool `json:"resetSni"`
	}
	_ = decodeJSON(r, &opts)
	used := s.usedPortSet(id)
	if opts.ResetPort {
		node.Port = inbound.RandomFreePort(used)
		node.Tag = fmt.Sprintf("%s-%d", strings.Split(node.Protocol, "-")[0], node.Port)
	}
	if opts.ResetSNI {
		node.Credentials.SNI = inbound.RandomSNI()
	}
	wipeSecrets(&node.Credentials)
	if err := inbound.FillNodeDefaults(&node, s.resolveShareHostForStack(node.IPStack), used); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !writeStoreError(w, s.store.SaveNode(node)) {
		return
	}
	s.store.AppendAuditLog("admin", s.clientIP(r), "Reset Credentials (Anti-Abuse)", node.Remark, "ok")
	if !s.applyCore(w) {
		return
	}
	s.writeNode(w, http.StatusOK, node)
}

func (s *Server) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	subs, err := s.store.ListSubscriptions()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, subs)
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var subItem model.Subscription
	if err := decodeJSON(r, &subItem); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid subscription json")
		return
	}
	s.createSubscriptions(w, r, subItem, 1)
}

func (s *Server) handleUpdateSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := s.store.GetSubscription(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "subscription not found")
		return
	}
	var patch model.Subscription
	if err := decodeJSON(r, &patch); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid subscription json")
		return
	}
	if target := optionalOutbound(patch.OverrideOutboundTag); target != optionalOutbound(existing.OverrideOutboundTag) && !s.validOutboundReference(w, target) {
		return
	}
	cfg, e := s.store.GetSettings()
	if !writeStoreError(w, e) {
		return
	}
	now := cfg.LocalTime(time.Now())
	// Only the persisted subscription owns progress. Ignore stale schedule fields in the editor.
	patch.CyclePolicy.CurrentCycle, patch.CyclePolicy.NextResetAt = 1, nil
	if err := patch.Validate(now); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	errCycleTotal := fmt.Errorf("total cycles cannot be less than current cycle")
	updated, _, err := s.store.MutateSubscriptions([]string{id}, func(current *model.Subscription) (bool, error) {
		patch.ID, patch.UsedUpGB, patch.UsedDownGB = id, current.UsedUpGB, current.UsedDownGB
		patch.Token, patch.CreatedAt = current.Token, current.CreatedAt
		patch.PauseReason = current.PauseReason
		if patch.Enabled != existing.Enabled {
			patch.PauseReason = ""
		} else {
			patch.Enabled = current.Enabled
		}
		if current.CyclePolicy.Enabled && patch.CyclePolicy.Enabled && current.CyclePolicy.IntervalDays == patch.CyclePolicy.IntervalDays {
			if patch.CyclePolicy.MaxCycles > 0 && patch.CyclePolicy.MaxCycles < current.CyclePolicy.CurrentCycle {
				return false, errCycleTotal
			}
			patch.CyclePolicy.CurrentCycle = max(1, current.CyclePolicy.CurrentCycle)
			if due := current.CyclePolicy.NextResetAt; due != nil && *due != "" {
				patch.CyclePolicy.NextResetAt = due
			}
		}
		patch.Evaluate(cfg.BillingMode, now)
		*current = patch
		return true, nil
	})
	if err == errCycleTotal {
		writeErr(w, 400, err.Error())
		return
	}
	if !writeStoreError(w, err) {
		return
	}
	patch = updated[0]
	if !writeStoreError(w, s.store.SaveRuleTargetBindings("subscription", id, patch.RuleIds)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, patch)
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.DeleteSubscription(id); err != nil {
		writeErr(w, http.StatusNotFound, "subscription not found")
		return
	}
	if !writeStoreError(w, s.store.SaveRuleTargetBindings("subscription", id, nil)) {
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleToggleSubscription(w http.ResponseWriter, r *http.Request) {
	cfg, e := s.store.GetSettings()
	if !writeStoreError(w, e) {
		return
	}
	now := cfg.LocalTime(time.Now())
	rejected := false
	rows, _, e := s.store.MutateSubscriptions([]string{r.PathValue("id")}, func(item *model.Subscription) (bool, error) {
		item.Enabled = !item.Enabled
		item.PauseReason = ""
		enable := item.Enabled
		item.Evaluate(cfg.BillingMode, now)
		rejected = enable && !item.Enabled
		return !rejected, nil
	})
	if !writeStoreError(w, e) {
		return
	}
	if rejected {
		writeErr(w, 409, "subscription expired or over quota")
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, 200, rows[0])
}
func (s *Server) handleResetSubscriptionToken(w http.ResponseWriter, r *http.Request) {
	rows, _, err := s.store.MutateSubscriptions([]string{r.PathValue("id")}, func(item *model.Subscription) (bool, error) {
		item.Token = inbound.RandomToken("sub_live_", 24)
		return true, nil
	})
	if !writeStoreError(w, err) {
		return
	}
	subItem := rows[0]
	s.store.AppendAuditLog("admin", s.clientIP(r), "Reset Sub Token", subItem.Name, "ok")
	if !s.applyCore(w) {
		return
	}
	writeJSON(w, http.StatusOK, subItem)
}

func (s *Server) handleServeSubscription(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Vary", "Accept, User-Agent")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	subItem, err := s.store.FindSubscriptionByToken(r.PathValue("token"))
	settings, settingsErr := s.store.GetSettings()
	if settingsErr != nil {
		writeErr(w, 503, "settings unavailable")
		return
	}
	now := settings.LocalTime(time.Now())
	subItem.Evaluate(settings.BillingMode, now)
	if err != nil || !subItem.Enabled {
		http.Error(w, "subscription invalid or disabled", http.StatusNotFound)
		return
	}
	nodes, _ := s.store.ListNodes()
	q := r.URL.Query()
	if q.Get("format") == "" && q.Get("target") == "" && (q.Get("view") == "page" || strings.Contains(r.Header.Get("Accept"), "text/html")) {
		sub.ServePage(w, subItem, nodes, settings, now)
		return
	}
	explicit := q.Get("format")
	if explicit == "" {
		explicit = q.Get("target")
	}
	addr := q.Get("addr")
	if addr == "" {
		addr = q.Get("ip")
	}
	if addr == "" {
		addr = "auto"
	}
	res := sub.Render(subItem, nodes, s.coreMgr.CollectHostStatus(), settings, sub.DetectFormat(explicit, r.UserAgent()), addr)
	w.Header().Set("Content-Type", res.ContentType)
	w.Header().Set("Subscription-Userinfo", res.UserinfoHeader)
	w.Header().Set("Profile-Title", res.ProfileTitle)
	w.Header().Set("Profile-Update-Interval", "12")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(res.Body)
}
