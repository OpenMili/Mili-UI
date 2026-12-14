package sub

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"gopkg.in/yaml.v3"
)

type RenderResult struct {
	ContentType    string
	UserinfoHeader string
	ProfileTitle   string
	Body           []byte
}

func DetectFormat(explicitFormat, userAgent string) string {
	switch strings.ToLower(strings.TrimSpace(explicitFormat)) {
	case "clash", "mihomo", "yaml":
		return "clash"
	case "singbox", "sing-box", "json":
		return "singbox"
	case "base64", "v2ray", "raw":
		return "base64"
	}
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "clash") || strings.Contains(ua, "mihomo") || strings.Contains(ua, "stash"):
		return "clash"
	case strings.Contains(ua, "sing-box") || strings.Contains(ua, "sfa") || strings.Contains(ua, "sfm") || strings.Contains(ua, "hiddify"):
		return "singbox"
	default:
		return "base64"
	}
}

func Render(sub model.Subscription, allNodes []model.ProxyNode, host model.HostStatus, settings model.PanelSettings, format, addrMode string) RenderResult {
	nodeMap := make(map[string]model.ProxyNode, len(allNodes))
	for _, n := range allNodes {
		nodeMap[n.ID] = n
	}
	type epItem struct {
		node     model.ProxyNode
		hostAddr string
		label    string
		creds    model.NodeCredentials
	}
	customV4 := strings.TrimSpace(settings.CustomShareHost)
	effectiveV6 := strings.Trim(strings.TrimSpace(settings.CustomShareHostV6), "[]")
	if effectiveV6 == "" {
		effectiveV6 = strings.Trim(strings.TrimSpace(host.PublicIPv6), "[]")
	}
	ipv6Ready := (host.IPv6Available || (settings.IPv6Enabled && effectiveV6 != "")) && effectiveV6 != ""

	eps := make([]epItem, 0, len(sub.NodeIds)*2)
	for _, id := range sub.NodeIds {
		n, ok := nodeMap[id]
		if !ok || !n.Enabled {
			continue
		}
		derived := deriveCredsForSub(sub, n)
		useV6 := (addrMode == "ipv6" || (addrMode == "auto" && (settings.DefaultShareAddress == "ipv6" || n.IPStack == "v6"))) && ipv6Ready && n.IPStack != "v4"
		primary := host.PublicIPv4
		if useV6 {
			primary = effectiveV6
		} else if customV4 != "" {
			primary = customV4
		} else if settings.DefaultShareAddress == "domain" && host.Hostname != "" && addrMode == "auto" {
			primary = host.Hostname
		}
		if primary == "" {
			if ipv6Ready {
				primary = effectiveV6
			} else {
				primary = "127.0.0.1"
			}
		}
		eps = append(eps, epItem{n, primary, n.Remark, derived})
		if (addrMode == "dual" || (addrMode == "auto" && (sub.IncludeIPv6Nodes || settings.DefaultShareAddress == "dual"))) && ipv6Ready && n.IPStack != "v4" && primary != effectiveV6 {
			eps = append(eps, epItem{n, effectiveV6, n.Remark + " [IPv6]", derived})
		}
	}

	const gb = 1024 * 1024 * 1024
	var expUnix int64
	if end := sub.Deadline(settings.LocalTime(time.Now()).Location()); !end.IsZero() {
		expUnix = end.Unix()
	}
	upGB, downGB := 0.0, model.Billed(sub.UsedUpGB, sub.UsedDownGB, settings.BillingMode)
	userinfo := fmt.Sprintf("upload=%d; download=%d; total=%d; expire=%d",
		int64(math.Round(upGB*gb)), int64(math.Round(downGB*gb)), int64(math.Round(sub.QuotaPerCycleGB*gb)), expUnix)

	switch format {
	case "clash":
		proxies := make([]map[string]any, 0, len(eps))
		names := make([]string, 0, len(eps))
		for _, ep := range eps {
			names = append(names, ep.label)
			p := map[string]any{"name": ep.label, "server": ep.hostAddr, "port": ep.node.Port}
			switch ep.node.Protocol {
			case "vless-reality":
				p["type"], p["uuid"], p["network"], p["tls"], p["udp"], p["flow"], p["servername"] = "vless", ep.creds.UUID, "tcp", true, true, "xtls-rprx-vision", ep.creds.SNI
				p["client-fingerprint"] = orStr(ep.creds.Fingerprint, "chrome")
				p["reality-opts"] = map[string]any{"public-key": ep.creds.PublicKey, "short-id": ep.creds.ShortID}
			case "hysteria2":
				p["type"], p["password"], p["sni"] = "hysteria2", ep.creds.Password, ep.creds.SNI
			case "trojan":
				p["type"], p["password"], p["sni"], p["udp"] = "trojan", ep.creds.Password, ep.creds.SNI, true
			case "vmess":
				p["type"], p["uuid"], p["alterId"], p["cipher"], p["tls"], p["servername"], p["network"] = "vmess", ep.creds.UUID, 0, "auto", true, ep.creds.SNI, "ws"
				p["ws-opts"] = map[string]any{"path": inbound.VMessWebSocketPath, "headers": map[string]any{"Host": ep.creds.SNI}}
			case "shadowsocks-2022":
				p["type"], p["cipher"], p["password"], p["udp"] = "ss", inbound.SS2022Method, ep.creds.Password, true
			case "socks5":
				p["type"], p["username"], p["password"], p["udp"] = "socks5", ep.creds.Username, ep.creds.Password, true
			case "http":
				p["type"], p["username"], p["password"] = "http", ep.creds.Username, ep.creds.Password
			}
			proxies = append(proxies, p)
		}
		const groupName = "Mili-UI Auto"
		body, _ := yaml.Marshal(map[string]any{
			"mixed-port": 7890, "allow-lan": false, "mode": "rule", "proxies": proxies,
			"proxy-groups": []map[string]any{{"name": groupName, "type": "select", "proxies": append([]string{"DIRECT"}, names...)}},
			"rules":        []string{"MATCH," + groupName},
		})
		return RenderResult{"text/yaml; charset=utf-8", userinfo, sub.Name, body}

	case "singbox":
		outbounds := make([]map[string]any, 0, len(eps)+2)
		tags := make([]string, 0, len(eps))
		for _, ep := range eps {
			tags = append(tags, ep.label)
			ob := map[string]any{"tag": ep.label, "server": ep.hostAddr, "server_port": ep.node.Port}
			switch ep.node.Protocol {
			case "vless-reality":
				ob["type"], ob["uuid"], ob["flow"] = "vless", ep.creds.UUID, "xtls-rprx-vision"
				ob["tls"] = map[string]any{
					"enabled": true, "server_name": ep.creds.SNI,
					"utls":    map[string]any{"enabled": true, "fingerprint": orStr(ep.creds.Fingerprint, "chrome")},
					"reality": map[string]any{"enabled": true, "public_key": ep.creds.PublicKey, "short_id": ep.creds.ShortID},
				}
			case "hysteria2", "trojan":
				ob["type"], ob["password"], ob["tls"] = ep.node.Protocol, ep.creds.Password, map[string]any{"enabled": true, "server_name": ep.creds.SNI}
			case "vmess":
				ob["type"], ob["uuid"], ob["alter_id"] = "vmess", ep.creds.UUID, 0
				ob["tls"] = map[string]any{"enabled": true, "server_name": ep.creds.SNI}
				ob["transport"] = map[string]any{"type": "ws", "path": inbound.VMessWebSocketPath}
			case "shadowsocks-2022":
				ob["type"], ob["method"], ob["password"] = "shadowsocks", inbound.SS2022Method, ep.creds.Password
			case "socks5":
				ob["type"], ob["username"], ob["password"] = "socks", ep.creds.Username, ep.creds.Password
			case "http":
				ob["type"], ob["username"], ob["password"] = "http", ep.creds.Username, ep.creds.Password
			}
			outbounds = append(outbounds, ob)
		}
		outbounds = append(outbounds, map[string]any{"type": "selector", "tag": "proxy", "outbounds": tags}, map[string]any{"type": "direct", "tag": "direct"})
		body, _ := json.MarshalIndent(map[string]any{"log": map[string]any{"level": "info"}, "outbounds": outbounds, "route": map[string]any{"final": "proxy"}}, "", "  ")
		return RenderResult{"application/json; charset=utf-8", userinfo, sub.Name, body}

	default:
		lines := make([]string, len(eps))
		for i, ep := range eps {
			lines[i] = inbound.BuildShareURI(ep.hostAddr, ep.node.Protocol, ep.node.Port, ep.label, ep.creds)
		}
		return RenderResult{"text/plain; charset=utf-8", userinfo, sub.Name, []byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n"))))}
	}
}

func deriveCredsForSub(sub model.Subscription, n model.ProxyNode) model.NodeCredentials {
	c := n.Credentials
	switch n.Protocol {
	case "vless-reality", "vmess":
		c.UUID = inbound.DeriveSubUUID(sub.Token, n.ID)
	case "hysteria2", "trojan":
		c.Password = inbound.DeriveSubPassword(sub.Token, n.ID, n.Port)
	case "shadowsocks-2022":
		c.Password = inbound.SS2022ServerKey(n.Credentials.Password) + ":" + inbound.DeriveSubSS2022Password(sub.Token, n.ID)
	case "socks5", "http":
		c.AuthEnabled, c.Username, c.Password = true, inbound.SubscriptionLogin(n.Protocol, sub.ID), inbound.DeriveSubPassword(sub.Token, n.ID, n.Port)
	}
	return c
}

func orStr(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
