package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func TestCompileListOrderAndOptInOutbounds(t *testing.T) {
	p := CompileParams{
		Nodes: []model.ProxyNode{
			{
				ID:          "node-1",
				Tag:         "vless-443",
				Protocol:    "vless-reality",
				IPStack:     "dual",
				Port:        443,
				Enabled:     true,
				OutboundTag: "custom-jp",
				Credentials: model.NodeCredentials{
					UUID:       "11111111-1111-4111-8111-111111111111",
					PrivateKey: "testpriv",
					ShortID:    "a1b2c3d4",
					SNI:        "www.microsoft.com",
				},
			},
			{
				ID:       "node-v6",
				Tag:      "hy2-v6",
				Protocol: "hysteria2",
				IPStack:  "v6",
				Port:     8443,
				Enabled:  true,
				Credentials: model.NodeCredentials{
					Password: "hy2pass",
					SNI:      "edge.openmili.net",
				},
			},
		},
		Subscriptions: []model.Subscription{
			{
				ID:      "sub-1",
				Name:    "VIP",
				Token:   "sub_live_1234567890abcdef",
				Enabled: true,
				NodeIds: []string{"node-1"},
			},
		},
		Warp: model.WarpConfig{Enabled: false, Endpoint: "162.159.193.10:2408"},
		VpnGate: model.VpnGatePoolConfig{
			Enabled: false,
		},
		Outbounds: []model.OutboundItem{
			{ID: "ob-1", Tag: "custom-jp", Kind: "socks", Server: "10.0.0.2:1080", Source: "custom"},
		},
		Rules: []model.RoutingRule{
			{ID: "r-g", Name: "global", Enabled: true, Priority: 1, Tier: "global", MatchType: "geosite", MatchValues: []string{"category-ads-all"}, OutboundTag: "block"},
			{ID: "r-n", Name: "node", Enabled: true, Priority: 2, Tier: "node", TargetIds: []string{"node-1"}, MatchType: "domain_suffix", MatchValues: []string{"openai.com"}, OutboundTag: "direct"},
			{ID: "r-s", Name: "sub", Enabled: true, Priority: 3, Tier: "subscription", TargetIds: []string{"sub-1"}, MatchType: "domain_suffix", MatchValues: []string{"openai.com"}, OutboundTag: "custom-jp"},
		},
		Settings: model.PanelSettings{DnsStrategy: "prefer_ipv4", LogLevel: "warn"},
	}

	raw, err := CompileConfig(p)
	if err != nil {
		t.Fatalf("CompileConfig: %v", err)
	}

	var doc struct {
		Inbounds []struct {
			Tag            string `json:"tag"`
			DomainStrategy string `json:"domain_strategy"`
			Users          []struct {
				Name string `json:"name"`
			} `json:"users"`
		} `json:"inbounds"`
		Outbounds []struct {
			Tag string `json:"tag"`
		} `json:"outbounds"`
		Route struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("Unmarshal compiled json: %v", err)
	}

	if len(doc.Inbounds) != 2 || len(doc.Inbounds[0].Users) != 2 {
		t.Fatalf("expected derived sub user on node-1, got %+v", doc.Inbounds)
	}
	if doc.Inbounds[1].DomainStrategy != "ipv6_only" {
		t.Fatalf("expected ipv6_only strategy on v6 inbound, got %q", doc.Inbounds[1].DomainStrategy)
	}

	for _, ob := range doc.Outbounds {
		if ob.Tag == "free-warp" {
			t.Fatal("disabled free-warp should not be compiled")
		}
	}

	if len(doc.Route.Rules) < 5 {
		t.Fatalf("expected at least 5 route rules, got %d", len(doc.Route.Rules))
	}
	if doc.Route.Rules[0]["rule_set"] == nil || doc.Route.Rules[0]["auth_user"] == nil || doc.Route.Rules[1]["rule_set"] == nil || doc.Route.Rules[2]["inbound"] == nil || doc.Route.Rules[4]["outbound"] != "custom-jp" || doc.Route.Rules[4]["auth_user"] == nil {
		t.Fatalf("expected global, then node, then subscription rule: %+v", doc.Route.Rules)
	}
}

func TestCycleStateMachineTransitions(t *testing.T) {
	due := "2026-12-01"
	node := model.ProxyNode{
		ID:              "n1",
		Tag:             "vless-443",
		Enabled:         true,
		UsedUpGB:        5,
		UsedDownGB:      12,
		QuotaPerCycleGB: 20,
		CyclePolicy: model.CycleResetPolicy{
			Enabled:             true,
			IntervalDays:        7,
			ResetTrafficOnCycle: true,
			MaxCycles:           2,
			CurrentCycle:        1,
			NextResetAt:         &due,
		},
	}

	beforeDue := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	changed, _ := EvaluateNodeCycle(&node, "bidirectional", beforeDue)
	if !changed || node.Enabled {
		t.Fatalf("expected bidirectional 2x quota exceeded -> node paused")
	}

	onDue := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	changed, _ = EvaluateNodeCycle(&node, "bidirectional", onDue)
	if !changed || !node.Enabled || node.CyclePolicy.CurrentCycle != 2 || node.UsedDownGB != 0 {
		t.Fatalf("expected cycle 2 reset & re-enable, got enabled=%v cycle=%d down=%v", node.Enabled, node.CyclePolicy.CurrentCycle, node.UsedDownGB)
	}

	nextDue := *node.CyclePolicy.NextResetAt
	afterFinal, _ := time.Parse("2006-01-02", nextDue)
	changed, _ = EvaluateNodeCycle(&node, "unidirectional", afterFinal)
	if !changed || node.Enabled || node.CyclePolicy.Enabled {
		t.Fatalf("expected node expired after reaching maxCycles=2, got enabled=%v", node.Enabled)
	}
}
