package core

import (
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

// Translate the generated config, never the stored records. Existing installations
// can still use their current core, including during an unsuccessful upgrade.
func adaptCoreConfig(doc map[string]any, version string) error {
	v := "v" + strings.TrimPrefix(version, "v")
	if !semver.IsValid(v) || semver.Compare(v, "v1.12.0-0") < 0 {
		return nil
	}
	route := doc["route"].(map[string]any)
	dns := doc["dns"].(map[string]any)
	servers := dns["servers"].([]map[string]any)
	local := ""
	for _, srv := range servers {
		if srv["address"] == "local" {
			local = srv["tag"].(string)
			break
		}
	}
	var extra bool
	for _, srv := range servers {
		address := srv["address"].(string)
		delete(srv, "address")
		delete(srv, "strategy")
		if address == "local" {
			srv["type"] = "local"
			continue
		}
		if srv["detour"] == "block" {
			return fmt.Errorf("DNS %v requires an available outbound", srv["tag"])
		}
		if ip, err := netip.ParseAddr(address); err == nil {
			srv["type"], srv["server"] = "udp", ip.String()
			continue
		}
		if !strings.Contains(address, "://") {
			address = "udp://" + address
		}
		parsed, err := url.Parse(address)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" {
			return fmt.Errorf("invalid DNS address for %v", srv["tag"])
		}
		switch parsed.Scheme {
		case "tls", "udp", "tcp", "quic":
			if parsed.Path != "" && parsed.Path != "/" || parsed.RawQuery != "" {
				return fmt.Errorf("invalid DNS path for %v", srv["tag"])
			}
		case "https", "h3":
			if parsed.Path != "" || parsed.RawQuery != "" {
				srv["path"] = parsed.RequestURI()
			}
		default:
			return fmt.Errorf("unsupported DNS scheme for %v", srv["tag"])
		}
		srv["type"], srv["server"] = parsed.Scheme, parsed.Hostname()
		if port := parsed.Port(); port != "" {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil || n == 0 {
				return fmt.Errorf("invalid DNS port for %v", srv["tag"])
			}
			srv["server_port"] = n
		}
		if _, err := netip.ParseAddr(parsed.Hostname()); err != nil {
			if local == "" {
				local = "om-bootstrap"
				extra = true
			}
			srv["domain_resolver"] = local
		}
	}
	if extra {
		servers = append(servers, map[string]any{"type": "local", "tag": local})
	}
	dns["servers"] = servers
	if len(servers) > 0 {
		route["default_domain_resolver"] = map[string]any{"server": servers[0]["tag"], "strategy": dns["strategy"]}
	}
	if mappings, ok := dns["rules"].([]map[string]any); ok && local != "" {
		for _, rule := range mappings {
			rule["server"] = local
		}
	}
	var pre []map[string]any
	for _, in := range doc["inbounds"].([]map[string]any) {
		if strategy, ok := in["domain_strategy"]; ok {
			pre = append(pre, map[string]any{"inbound": in["tag"], "action": "resolve", "strategy": strategy})
			delete(in, "domain_strategy")
		}
		if in["sniff"] == true {
			pre = append(pre, map[string]any{"inbound": in["tag"], "action": "sniff"})
			delete(in, "sniff")
		}
	}
	rules := route["rules"].([]map[string]any)
	for _, rule := range rules {
		if rule["outbound"] == "block" {
			delete(rule, "outbound")
			rule["action"] = "reject"
		}
	}
	if len(pre) > 0 {
		route["rules"] = append(pre, rules...)
	}
	var endpoints, outs []map[string]any
	for _, ob := range doc["outbounds"].([]map[string]any) {
		delete(ob, "domain_strategy")
		switch ob["type"] {
		case "block":
			continue
		case "wireguard":
			peer := map[string]any{"address": ob["server"], "port": ob["server_port"], "public_key": ob["peer_public_key"], "allowed_ips": []string{"0.0.0.0/0", "::/0"}}
			if r, ok := ob["reserved"]; ok {
				peer["reserved"] = r
			}
			ep := map[string]any{"type": "wireguard", "tag": ob["tag"], "address": ob["local_address"], "private_key": ob["private_key"], "mtu": ob["mtu"], "peers": []map[string]any{peer}}
			if d, ok := ob["detour"]; ok {
				ep["detour"] = d
			}
			endpoints = append(endpoints, ep)
		default:
			outs = append(outs, ob)
		}
	}
	doc["outbounds"] = outs
	if len(endpoints) > 0 {
		doc["endpoints"] = endpoints
	}
	if semver.Compare(v, "v1.14.0-0") >= 0 {
		for _, set := range route["rule_set"].([]map[string]any) {
			if set["download_detour"] == "direct" {
				delete(set, "download_detour")
				set["http_client"] = map[string]any{"detour": "direct"}
			}
		}
	}
	return nil
}
