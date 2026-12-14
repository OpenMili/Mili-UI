package core

import (
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/model"
	"testing"
)

func TestUnavailableOutboundAndDetourChainFailClosed(t *testing.T) {
	raw, err := CompileConfig(CompileParams{
		Nodes: []model.ProxyNode{{ID: "node", Tag: "node", Protocol: "http", Enabled: true, Port: 8081, OutboundTag: "deleted"}},
		Outbounds: []model.OutboundItem{
			{Tag: "via-deleted", Source: "custom", Kind: "socks5", Server: "127.0.0.1:1080", DetourTag: "deleted"},
			{Tag: "legacy-marketplace", Source: "marketplace", Kind: "socks5", Server: "127.0.0.1:1080"},
		},
		Rules:        []model.RoutingRule{{ID: "rule", Tier: "global", Enabled: true, MatchType: "domain_suffix", MatchValues: []string{"test"}, OutboundTag: "via-deleted"}},
		DnsUpstreams: []model.DnsUpstream{{Tag: "secured-dns", Address: "1.1.1.1", Enabled: true, Detour: "deleted"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Outbounds []struct{ Tag string }
		Route     struct{ Rules []struct{ Outbound string } }
		DNS       struct{ Servers []struct{ Detour string } }
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Outbounds) != 2 || len(config.Route.Rules) != 2 || config.Route.Rules[0].Outbound != "block" || config.Route.Rules[1].Outbound != "block" || len(config.DNS.Servers) != 1 || config.DNS.Servers[0].Detour != "block" {
		t.Fatalf("unavailable outbounds did not fail closed: %s", raw)
	}
}
