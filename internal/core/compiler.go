package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

type CompileParams struct {
	CoreVersion     string
	Nodes           []model.ProxyNode
	Subscriptions   []model.Subscription
	Outbounds       []model.OutboundItem
	Warp            model.WarpConfig
	VpnGate         model.VpnGatePoolConfig
	AuxFree         []model.AuxiliaryFreeNode
	Rules           []model.RoutingRule
	Settings        model.PanelSettings
	Certificates    []model.ManagedCertificate
	DnsUpstreams    []model.DnsUpstream
	HostMappings    []model.HostMapping
	RuleSets        []model.RuleSetItem
	ClashAPIPort    int
	ClashSecret     string
	DefaultCertPath string
	DefaultKeyPath  string
}

func CompileConfig(p CompileParams) ([]byte, error) {
	if p.ClashAPIPort <= 0 {
		p.ClashAPIPort = 9090
	}
	now := p.Settings.LocalTime(time.Now())
	var activeSubs []model.Subscription
	subscribed := map[string]bool{}
	for _, s := range p.Subscriptions {
		for _, id := range s.NodeIds {
			subscribed[id] = true
		}
		s.Evaluate(p.Settings.BillingMode, now)
		if s.Enabled {
			activeSubs = append(activeSubs, s)
		}
	}
	certMap := make(map[string]model.ManagedCertificate, len(p.Certificates))
	for _, c := range p.Certificates {
		certMap[c.ID] = c
	}
	nodeByID := make(map[string]model.ProxyNode, len(p.Nodes))
	for i := range p.Nodes {
		n := p.Nodes[i]
		EvaluateNodeCycle(&n, p.Settings.BillingMode, now)
		nodeByID[n.ID] = n
	}

	sbInbounds := make([]map[string]any, 0, len(p.Nodes))
	for _, original := range p.Nodes {
		node := nodeByID[original.ID]
		if !node.Enabled {
			continue
		}
		var refSubs []model.Subscription
		for _, sub := range activeSubs {
			if slices.Contains(sub.NodeIds, node.ID) {
				refSubs = append(refSubs, sub)
			}
		}
		// Never turn an exhausted subscription-only listener into an anonymous proxy.
		if (node.Protocol == "socks5" || node.Protocol == "http") && !node.Credentials.AuthEnabled && subscribed[node.ID] && len(refSubs) == 0 {
			continue
		}
		listen := "::"
		if node.IPStack == "v4" || (node.IPStack != "v6" && !p.Settings.IPv6Enabled) {
			listen = "0.0.0.0"
		}
		if ip, err := netip.ParseAddr(node.Listen); err == nil && ip.IsLoopback() {
			listen = ip.String()
		}
		ib := map[string]any{"tag": node.Tag, "listen": listen, "listen_port": node.Port}
		if node.IPStack == "v6" {
			ib["domain_strategy"] = "ipv6_only"
		} else if node.IPStack == "v4" {
			ib["domain_strategy"] = "ipv4_only"
		}
		if p.Settings.SniffEnabled {
			ib["sniff"] = true
		}

		addTLS := func(defSNI string) map[string]any {
			cert, ok := certMap[node.Credentials.CertID]
			sni := orDefault(node.Credentials.SNI, defSNI)
			if ok && cert.Domain != "" && node.Credentials.SNI == "" {
				sni = cert.Domain
			}
			tlsObj := map[string]any{"enabled": true, "server_name": sni}
			if ok && cert.CertPath != "" && cert.KeyPath != "" {
				tlsObj["certificate_path"], tlsObj["key_path"] = cert.CertPath, cert.KeyPath
			} else if p.DefaultCertPath != "" && p.DefaultKeyPath != "" {
				tlsObj["certificate_path"], tlsObj["key_path"] = p.DefaultCertPath, p.DefaultKeyPath
			}
			return tlsObj
		}

		switch node.Protocol {
		case "vless-reality":
			ib["type"] = "vless"
			users := []map[string]any{{"name": "node:" + node.ID, "uuid": orDefault(node.Credentials.UUID, "00000000-0000-0000-0000-000000000000"), "flow": "xtls-rprx-vision"}}
			for _, sub := range refSubs {
				users = append(users, map[string]any{"name": "sub:" + sub.ID, "uuid": inbound.DeriveSubUUID(sub.Token, node.ID), "flow": "xtls-rprx-vision"})
			}
			ib["users"] = users
			sni := orDefault(node.Credentials.SNI, "www.microsoft.com")
			reality := map[string]any{"enabled": true, "handshake": map[string]any{"server": sni, "server_port": 443}, "short_id": []string{orDefault(node.Credentials.ShortID, "a7f39c12")}}
			if node.Credentials.PrivateKey != "" {
				reality["private_key"] = node.Credentials.PrivateKey
			}
			ib["tls"] = map[string]any{"enabled": true, "server_name": sni, "reality": reality}

		case "hysteria2", "trojan":
			ib["type"] = node.Protocol
			users := []map[string]any{{"name": "node:" + node.ID, "password": orDefault(node.Credentials.Password, "om_pass")}}
			for _, sub := range refSubs {
				users = append(users, map[string]any{"name": "sub:" + sub.ID, "password": inbound.DeriveSubPassword(sub.Token, node.ID, node.Port)})
			}
			ib["users"] = users
			ib["tls"] = addTLS("edge.openmili.net")
			if node.Protocol == "hysteria2" && node.SpeedLimitMbps > 0 {
				ib["up_mbps"], ib["down_mbps"] = node.SpeedLimitMbps, node.SpeedLimitMbps
			}

		case "vmess":
			ib["type"] = "vmess"
			users := []map[string]any{{"name": "node:" + node.ID, "uuid": orDefault(node.Credentials.UUID, "00000000-0000-0000-0000-000000000000"), "alterId": 0}}
			for _, sub := range refSubs {
				users = append(users, map[string]any{"name": "sub:" + sub.ID, "uuid": inbound.DeriveSubUUID(sub.Token, node.ID), "alterId": 0})
			}
			ib["users"] = users
			ib["tls"] = addTLS("cdn.openmili.net")
			ib["transport"] = map[string]any{"type": "ws", "path": inbound.VMessWebSocketPath}

		case "shadowsocks-2022":
			ib["type"], ib["method"], ib["password"] = "shadowsocks", inbound.SS2022Method, node.Credentials.Password
			if len(refSubs) > 0 {
				ib["password"] = inbound.SS2022ServerKey(node.Credentials.Password)
				users := []map[string]any{{"name": "node:" + node.ID, "password": node.Credentials.Password}}
				for _, sub := range refSubs {
					users = append(users, map[string]any{"name": "sub:" + sub.ID, "password": inbound.DeriveSubSS2022Password(sub.Token, node.ID)})
				}
				ib["users"] = users
			}

		case "socks5", "http":
			if node.Protocol == "socks5" {
				ib["type"] = "socks"
			} else {
				ib["type"] = "http"
			}
			if node.Credentials.AuthEnabled || len(refSubs) > 0 {
				users := make([]map[string]any, 0, 1+len(refSubs))
				if node.Credentials.AuthEnabled {
					if node.Credentials.Username == "" || node.Credentials.Password == "" {
						return nil, fmt.Errorf("node %q requires a username and password", node.Tag)
					}
					users = append(users, map[string]any{"username": node.Credentials.Username, "password": node.Credentials.Password})
				}
				for _, sub := range refSubs {
					users = append(users, map[string]any{"username": inbound.SubscriptionLogin(node.Protocol, sub.ID), "password": inbound.DeriveSubPassword(sub.Token, node.ID, node.Port)})
				}
				ib["users"] = users
			}
		}
		sbInbounds = append(sbInbounds, ib)
	}

	dnsStrat := p.Settings.DnsStrategy
	if dnsStrat == "" {
		if p.Settings.IPv6Enabled {
			dnsStrat = "prefer_ipv4"
		} else {
			dnsStrat = "ipv4_only"
		}
	}
	sbOutbounds := buildOutbounds(p, dnsStrat)
	knownOutbounds := make(map[string]string, len(sbOutbounds))
	for _, ob := range sbOutbounds {
		if tag, ok := ob["tag"].(string); ok {
			knownOutbounds[tag] = ob["type"].(string)
		}
	}
	resolveOb := func(tag string) string {
		if knownOutbounds[tag] != "" {
			return tag
		}
		return "block"
	}

	sbRuleSets := make([]map[string]any, 0, len(p.RuleSets))
	// Installed sets are a catalog. Only load those actually used by a compiled rule.
	// An unrelated remote download must not prevent a fresh core from starting.
	availableSets := make(map[string]model.RuleSetItem, len(p.RuleSets))
	for _, rs := range p.RuleSets {
		if rs.Enabled {
			availableSets[rs.Tag] = rs
		}
	}
	knownRuleSets := make(map[string]bool)
	ensureRuleSet := func(r model.RoutingRule) {
		if r.MatchType != "geosite" && r.MatchType != "geoip" {
			return
		}
		for _, v := range r.MatchValues {
			tag := r.MatchType + "-" + v
			if knownRuleSets[tag] {
				continue
			}
			knownRuleSets[tag] = true
			if rs, ok := availableSets[tag]; ok {
				if rs.LocalPath != "" {
					sbRuleSets = append(sbRuleSets, map[string]any{"tag": tag, "type": "local", "format": rs.Format, "path": rs.LocalPath})
				} else {
					sbRuleSets = append(sbRuleSets, map[string]any{"tag": tag, "type": "remote", "format": orDefault(rs.Format, "binary"), "url": rs.URL, "download_detour": "direct"})
				}
				continue
			}
			repo := "sing-geosite"
			if r.MatchType == "geoip" {
				repo = "sing-geoip"
			}
			sbRuleSets = append(sbRuleSets, map[string]any{
				"tag": tag, "type": "remote", "format": "binary",
				"url": "https://raw.githubusercontent.com/SagerNet/" + repo + "/rule-set/" + tag + ".srs", "download_detour": "direct",
			})
		}
	}

	sbRules := make([]map[string]any, 0, len(p.Rules)+len(p.Nodes)+len(activeSubs))

	// The bundled core includes the matched rule in its connection feed but not the user.
	// Scope each applicable branch to one subscriber; keep the unscoped branch for direct credentials.
	httpUsers := map[string]bool{}
	for _, s := range activeSubs {
		for _, id := range s.NodeIds {
			if nodeByID[id].Protocol == "http" {
				httpUsers[s.ID] = true
				break
			}
		}
	}
	appendRule := func(fields map[string]any, r model.RoutingRule, user string) {
		if user != "" {
			names := []string{"sub:" + user}
			if httpUsers[user] {
				names = append(names, inbound.SubscriptionLogin("http", user))
			}
			fields["auth_user"] = names
		}
		fields["outbound"] = resolveOb(r.OutboundTag)
		if len(r.OutboundTags) > 0 && r.OutboundTag != "block" {
			fields["outbound"] = r.OutboundTag
		}
		ensureRuleSet(r)
		applyRuleMatcher(fields, r)
		sbRules = append(sbRules, fields)
	}
	byNode := map[string][]string{}
	for _, s := range activeSubs {
		for _, id := range s.NodeIds {
			byNode[id] = append(byNode[id], s.ID)
		}
	}
	emitNode := func(n model.ProxyNode, r model.RoutingRule) {
		for _, id := range byNode[n.ID] {
			appendRule(map[string]any{"inbound": []string{n.Tag}}, r, id)
		}
		appendRule(map[string]any{"inbound": []string{n.Tag}}, r, "")
	}
	autoGroups := map[string]bool{}
	routing.Walk(p.Rules, func(r model.RoutingRule) bool {
		if len(r.OutboundTags) > 0 {
			members := routing.ActiveExits(r, knownOutbounds)
			if len(members) == 0 {
				r.OutboundTag = "block"
			} else if !autoGroups[r.OutboundTag] {
				autoGroups[r.OutboundTag] = true
				sbOutbounds = append(sbOutbounds, urlTestGroup(r.OutboundTag, members))
			}
		}
		switch r.Tier {
		case "subscription":
			for _, id := range r.TargetIds {
				if id != "" {
					appendRule(map[string]any{}, r, id)
				}
			}
		case "node", "port":
			for _, original := range p.Nodes {
				n := nodeByID[original.ID]
				if n.Enabled && routing.MatchesNode(r, n) {
					emitNode(n, r)
				}
			}
		case "global":
			for _, s := range activeSubs {
				appendRule(map[string]any{}, r, s.ID)
			}
			fields := map[string]any{}
			if r.MatchType == "final" {
				fields["network"] = []string{"tcp", "udp"}
			}
			appendRule(fields, r, "")
		}
		return false
	}, func(kind int) bool {
		switch kind {
		case routing.SubscriptionDefault:
			for _, s := range activeSubs {
				if s.OverrideOutboundTag != nil && *s.OverrideOutboundTag != "" {
					appendRule(map[string]any{}, model.RoutingRule{OutboundTag: *s.OverrideOutboundTag}, s.ID)
				}
			}
		case routing.NodeDefault:
			for _, original := range p.Nodes {
				n := nodeByID[original.ID]
				if n.Enabled && n.OutboundTag != "" && n.OutboundTag != "direct" {
					emitNode(n, model.RoutingRule{OutboundTag: n.OutboundTag})
				}
			}
		}
		return false
	})
	for _, s := range activeSubs {
		appendRule(map[string]any{}, model.RoutingRule{OutboundTag: "direct"}, s.ID)
	}

	dnsServers := make([]map[string]any, 0, len(p.DnsUpstreams)+2)
	hasLocalDNS := false
	for _, d := range p.DnsUpstreams {
		if !d.Enabled {
			continue
		}
		if d.Tag == "dns-local" || d.Address == "local" {
			hasLocalDNS = true
		}
		srv := map[string]any{"tag": d.Tag, "address": d.Address, "strategy": d.Strategy}
		if d.Detour != "" && d.Detour != "direct" {
			srv["detour"] = resolveOb(d.Detour)
		}
		dnsServers = append(dnsServers, srv)
	}
	if len(dnsServers) == 0 || (len(p.HostMappings) > 0 && !hasLocalDNS) {
		dnsServers = append(dnsServers, map[string]any{"tag": "dns-local", "address": "local"})
	}
	dnsSection := map[string]any{"servers": dnsServers, "strategy": dnsStrat}
	if len(p.HostMappings) > 0 {
		domains := make([]string, 0, len(p.HostMappings))
		for _, hm := range p.HostMappings {
			if d := strings.TrimSpace(hm.Domain); d != "" {
				domains = append(domains, d)
			}
		}
		if len(domains) > 0 {
			dnsSection["rules"] = []map[string]any{{"domain": domains, "server": "dns-local"}}
		}
	}

	clash := map[string]any{"external_controller": "127.0.0.1:" + strconv.Itoa(p.ClashAPIPort)}
	if p.ClashSecret != "" {
		clash["secret"] = p.ClashSecret
	}
	doc := map[string]any{
		"log":          map[string]any{"level": orDefault(p.Settings.LogLevel, "warn"), "timestamp": true},
		"dns":          dnsSection,
		"inbounds":     sbInbounds,
		"outbounds":    sbOutbounds,
		"route":        map[string]any{"rule_set": sbRuleSets, "rules": sbRules, "final": "direct"},
		"experimental": map[string]any{"clash_api": clash},
	}
	if err := adaptCoreConfig(doc, p.CoreVersion); err != nil {
		return nil, err
	}
	return json.MarshalIndent(doc, "", "  ")
}

func urlTestGroup(tag string, members []string) map[string]any {
	return map[string]any{"type": "urltest", "tag": tag, "outbounds": members, "interval": "3m", "tolerance": 50, "url": "https://www.gstatic.com/generate_204"}
}

func buildOutbounds(p CompileParams, dnsStrat string) []map[string]any {
	sbOutbounds := []map[string]any{
		{"type": "direct", "tag": "direct", "domain_strategy": dnsStrat},
		{"type": "block", "tag": "block"},
	}

	if p.Warp.Enabled && validWGKey(p.Warp.PrivateKey) {
		host, port := splitHostPort(p.Warp.Endpoint, 2408)
		warpOb := map[string]any{
			"type": "wireguard", "tag": "free-warp", "server": host, "server_port": port,
			"local_address":   []string{orDefault(p.Warp.AssignedIPv4, "172.16.0.2") + "/32", orDefault(p.Warp.AssignedIPv6, "2606:4700:d0::a29f:c10a") + "/128"},
			"peer_public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=", "mtu": 1280,
		}
		if p.Warp.PrivateKey != "" {
			warpOb["private_key"] = p.Warp.PrivateKey
		}
		if len(p.Warp.Reserved) > 0 {
			warpOb["reserved"] = p.Warp.Reserved
		}
		sbOutbounds = append(sbOutbounds, warpOb)
	}

	if p.VpnGate.Enabled {
		for _, vn := range p.VpnGate.Nodes {
			if !vn.Active || vn.BridgePort == nil {
				continue
			}
			suf := vn.ID
			if len(suf) > 0 {
				suf = suf[len(suf)-1:]
			}
			sbOutbounds = append(sbOutbounds, map[string]any{"type": "socks", "tag": "vpngate-" + strings.ToLower(vn.CountryCode) + "-" + suf, "server": "127.0.0.1", "server_port": *vn.BridgePort, "version": "5"})
		}
	}

	for _, f := range p.AuxFree {
		if !f.Enabled {
			continue
		}
		defPort := 19210
		if f.ID == "tor" {
			defPort = 9050
		}
		host, port := splitHostPort(f.LocalSocksAddr, defPort)
		sbOutbounds = append(sbOutbounds, map[string]any{"type": "socks", "tag": "free-" + f.ID, "server": host, "server_port": port})
	}

	for _, o := range p.Outbounds {
		if o.Source != "marketplace" && o.Source != "custom" {
			continue
		}
		if o.Source == "marketplace" && o.ProviderOrderID == "" {
			continue
		}
		if o.Kind == "urltest" || o.Kind == "selector" {
			if o.Kind == "urltest" && len(o.Members) > 0 {
				sbOutbounds = append(sbOutbounds, urlTestGroup(o.Tag, o.Members))
			}
			continue
		}
		host, port := splitHostPort(o.Server, 443)
		kind := o.Kind
		if kind == "provider-residential" || kind == "socks5" {
			kind = "socks"
		}
		if kind == "wireguard" {
			if o.Credentials == nil || !validWGKey(o.Credentials.PrivateKey) || !validWGKey(o.Credentials.PublicKey) {
				continue
			}
			wgOb := map[string]any{
				"type": "wireguard", "tag": o.Tag, "server": host, "server_port": port,
				"local_address": localAddresses(o.Credentials), "private_key": o.Credentials.PrivateKey,
				"peer_public_key": o.Credentials.PublicKey, "mtu": 1280,
			}
			if o.DetourTag != "" && o.DetourTag != "direct" {
				wgOb["detour"] = o.DetourTag
			}
			sbOutbounds = append(sbOutbounds, wgOb)
			continue
		}
		ob := map[string]any{"type": kind, "tag": o.Tag, "server": host, "server_port": port}
		if c := o.Credentials; c != nil {
			if c.Username != "" {
				ob["username"] = c.Username
			}
			if c.Password != "" {
				ob["password"] = c.Password
			}
			if c.UUID != "" {
				ob["uuid"] = c.UUID
			}
			if c.SNI != "" {
				ob["tls"] = map[string]any{"enabled": true, "server_name": c.SNI}
			}
		}
		if (kind == "hysteria2" || kind == "trojan") && ob["tls"] == nil {
			ob["tls"] = map[string]any{"enabled": true, "server_name": host}
		}
		if o.DetourTag != "" && o.DetourTag != "direct" {
			ob["detour"] = o.DetourTag
		}
		sbOutbounds = append(sbOutbounds, ob)
	}

	// Remove unavailable detour chains and ambiguous tags before route resolution.
	byTag := make(map[string]map[string]any, len(sbOutbounds))
	for i, out := range sbOutbounds {
		tag := out["tag"].(string)
		if tag == "" || (i >= 2 && (tag == "direct" || tag == "block")) {
			continue
		}
		if _, exists := byTag[tag]; exists {
			byTag[tag] = nil
		} else {
			byTag[tag] = out
		}
	}
	state := make(map[string]uint8, len(byTag))
	var usable func(string) bool
	usable = func(tag string) bool {
		switch state[tag] {
		case 1:
			return false
		case 2:
			return true
		}
		out := byTag[tag]
		if out == nil {
			return false
		}
		state[tag] = 1
		if detour, ok := out["detour"].(string); ok && !usable(detour) {
			return false
		}
		if members, ok := out["outbounds"].([]string); ok {
			available := []string{}
			for _, member := range members {
				if member != "direct" && member != "block" && byTag[member] != nil && byTag[member]["type"] != "urltest" && usable(member) {
					available = append(available, member)
				}
			}
			if len(available) == 0 {
				return false
			}
			out["outbounds"] = available
		}
		state[tag] = 2
		return true
	}
	result := make([]map[string]any, 0, len(byTag))
	for i, out := range sbOutbounds {
		tag := out["tag"].(string)
		if i >= 2 && (tag == "direct" || tag == "block") {
			continue
		}
		if usable(tag) {
			result = append(result, out)
		}
	}
	return result
}

func localAddresses(c *model.OutboundCredentials) []string {
	if len(c.LocalAddresses) > 0 {
		return c.LocalAddresses
	}
	return []string{"10.2.0.2/32"}
}

func applyRuleMatcher(dst map[string]any, r model.RoutingRule) {
	switch r.MatchType {
	case "geosite", "geoip":
		sets := make([]string, len(r.MatchValues))
		for i, v := range r.MatchValues {
			sets[i] = r.MatchType + "-" + v
		}
		dst["rule_set"] = sets
	case "domain_suffix", "ip_cidr":
		dst[r.MatchType] = r.MatchValues
	case "port":
		var ports []int
		for _, v := range r.MatchValues {
			if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p > 0 {
				ports = append(ports, p)
			}
		}
		dst["port"] = ports
	}
}

func splitHostPort(input string, defaultPort int) (string, int) {
	clean := strings.TrimSpace(input)
	if clean == "" {
		return "127.0.0.1", defaultPort
	}
	if host, portStr, err := net.SplitHostPort(clean); err == nil {
		if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
			return strings.Trim(host, "[]"), p
		}
		return strings.Trim(host, "[]"), defaultPort
	}
	return strings.Trim(clean, "[]"), defaultPort
}

func orDefault(v, d string) string {
	if strings.TrimSpace(v) == "" {
		return d
	}
	return v
}

func validWGKey(k string) bool {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k))
	return err == nil && len(raw) == 32
}
