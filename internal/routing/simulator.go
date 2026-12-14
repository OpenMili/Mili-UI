package routing

import (
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/openmili/openmili-vpn/internal/model"
)

type SimulateRequest struct {
	SubscriptionID string `json:"subscriptionId"`
	NodeID         string `json:"nodeId"`
	InboundPort    int    `json:"inboundPort,omitempty"`
	Target         string `json:"target"`
}

type SimulateStep struct {
	Tier     string `json:"tier"`
	Hit      bool   `json:"hit"`
	Outbound string `json:"outbound,omitempty"`
	RuleName string `json:"ruleName,omitempty"`
	RuleID   string `json:"ruleId,omitempty"`
	Source   string `json:"source,omitempty"`
	Note     string `json:"note"`
}

type SimulateResponse struct {
	Unverified    bool           `json:"unverified,omitempty"`
	FinalOutbound string         `json:"finalOutbound"`
	OutboundTags  []string       `json:"outboundTags,omitempty"`
	Steps         []SimulateStep `json:"steps"`
}

func Simulate(req SimulateRequest, nodes []model.ProxyNode, subs []model.Subscription, rules []model.RoutingRule) SimulateResponse {
	return SimulateWithSets(req, nodes, subs, rules, nil)
}

type SetLookup func(tag, host string) (hit, known bool)

func SimulateWithSets(req SimulateRequest, nodes []model.ProxyNode, subs []model.Subscription, rules []model.RoutingRule, lookup SetLookup) (result SimulateResponse) {
	targetHost, targetPort := splitTarget(req.Target)
	uncertain := false
	defer func() { result.Unverified = uncertain }()
	evaluate := func(r *model.RoutingRule) bool {
		if r.MatchType != "geoip" && r.MatchType != "geosite" {
			return matchRule(r, targetHost, targetPort)
		}
		_, ipErr := netip.ParseAddr(targetHost)
		if r.MatchType == "geosite" && ipErr == nil {
			return false
		}
		if r.MatchType == "geoip" && ipErr != nil {
			uncertain = true
			return false
		}
		missed := false
		for _, value := range r.MatchValues {
			if lookup == nil {
				missed = true
				break
			}
			hit, known := lookup(r.MatchType+"-"+value, targetHost)
			if known && hit {
				return true
			}
			if !known {
				missed = true
			}
		}
		uncertain = uncertain || missed
		return false
	}
	var sub *model.Subscription
	for i := range subs {
		if req.SubscriptionID != "" && subs[i].ID == req.SubscriptionID {
			sub = &subs[i]
			break
		}
	}
	var node *model.ProxyNode
	for i := range nodes {
		if (req.NodeID != "" && nodes[i].ID == req.NodeID) || (req.InboundPort > 0 && nodes[i].Port == req.InboundPort) {
			node = &nodes[i]
			break
		}
	}
	if node == nil && req.InboundPort > 0 {
		node = &model.ProxyNode{Port: req.InboundPort}
	}
	// Keep the legacy tier code for old clients, but report rows in actual match order.
	tier := map[string]string{"subscription": "P1", "node": "P2", "port": "P2", "global": "P3"}
	hit := func(scope, tag, note string) bool {
		result.FinalOutbound = tag
		result.Steps = append(result.Steps, SimulateStep{Tier: tier[scope], Hit: true, Outbound: tag, Source: scope, Note: note})
		return true
	}
	Walk(rules, func(r model.RoutingRule) bool {
		switch r.Tier {
		case "subscription":
			if sub == nil || !slices.Contains(r.TargetIds, sub.ID) {
				return false
			}
		case "node", "port":
			if node == nil || !MatchesNode(r, *node) {
				return false
			}
		case "global":
		default:
			return false
		}
		step := SimulateStep{Tier: tier[r.Tier], RuleID: r.ID, RuleName: r.Name, Source: r.Tier, Hit: evaluate(&r), Note: "no match"}
		if step.Hit {
			result.FinalOutbound = r.OutboundTag
			result.OutboundTags = r.OutboundTags
			step.Outbound = r.OutboundTag
			step.Note = "matched rule"
		}
		result.Steps = append(result.Steps, step)
		return step.Hit
	}, func(kind int) bool {
		if kind == SubscriptionDefault && sub != nil && sub.OverrideOutboundTag != nil && *sub.OverrideOutboundTag != "" {
			return hit("subscription", *sub.OverrideOutboundTag, "subscription default")
		}
		if kind == NodeDefault && node != nil && node.OutboundTag != "" && node.OutboundTag != "direct" {
			return hit("node", node.OutboundTag, "node default")
		}
		return false
	})
	if result.FinalOutbound == "" {
		hit("global", "direct", "default direct")
	}
	return result
}

func matchRule(r *model.RoutingRule, host string, port int) bool {
	if r.MatchType == "final" {
		return true
	}
	hostLower := strings.ToLower(strings.TrimSpace(host))
	for _, v := range r.MatchValues {
		val := strings.ToLower(strings.TrimSpace(v))
		if val == "" {
			continue
		}
		switch r.MatchType {
		case "domain_suffix":
			val = strings.TrimPrefix(val, ".")
			if hostLower == val || strings.HasSuffix(hostLower, "."+val) {
				return true
			}
		case "ip_cidr":
			if addr, err := netip.ParseAddr(hostLower); err == nil {
				if pfx, perr := netip.ParsePrefix(val); perr == nil && pfx.Contains(addr) {
					return true
				}
			}
		case "port":
			if p, err := strconv.Atoi(val); err == nil && p == port {
				return true
			}
		}
	}
	return false
}

// A bare hostname uses HTTPS by default. Handle explicit URL ports and IPv6
// literals without treating the last IPv6 segment as a port.
func ValidTestTarget(target string) bool {
	if len(target) > 300 {
		return false
	}
	host, port := splitTarget(target)
	if host == "" || port < 1 || port > 65535 {
		return false
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == ""
	}
	return domainSuffix(host) == host
}
func splitTarget(target string) (string, int) {
	t := strings.ToLower(strings.TrimSpace(target))
	if ip, e := netip.ParseAddr(t); e == nil {
		return ip.String(), 443
	}
	if !strings.Contains(t, "://") {
		t = "https://" + t
	}
	u, err := url.Parse(t)
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.HasSuffix(u.Host, ":") {
		return "", 0
	}
	p := 443
	if u.Scheme == "http" {
		p = 80
	}
	if u.Port() != "" {
		p, _ = strconv.Atoi(u.Port())
	}
	return strings.TrimSuffix(u.Hostname(), "."), p
}
