package routing

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"testing"
)

func TestFirstMatchingRuleInList(t *testing.T) {
	override := "subscription-exit"
	nodes := []model.ProxyNode{{ID: "n", Port: 8443, Enabled: true, OutboundTag: "node-exit"}}
	subs := []model.Subscription{{ID: "s", Enabled: true, NodeIds: []string{"n"}, OverrideOutboundTag: &override}}
	rules := []model.RoutingRule{
		{ID: "specific", Tier: "subscription", TargetIds: []string{"s"}, Enabled: true, Priority: 3, MatchType: "final", OutboundTag: "via-sub-rule"},
		{ID: "port", Tier: "port", TargetIds: []string{"8443"}, Enabled: true, Priority: 2, MatchType: "port", MatchValues: []string{"443"}, OutboundTag: "via-port"},
		{ID: "site", Tier: "global", Enabled: true, Priority: 1, MatchType: "domain_suffix", MatchValues: []string{"example.org"}, OutboundTag: "via-site"},
	}
	req := SimulateRequest{SubscriptionID: "s", NodeID: "n", Target: "https://www.example.org/path"}
	check := func(want string) {
		t.Helper()
		r := Simulate(req, nodes, subs, rules)
		if r.FinalOutbound != want || !r.Steps[len(r.Steps)-1].Hit {
			t.Fatalf("want %s, got %+v", want, r)
		}
	}
	check("via-site")
	rules[2].Enabled = false
	check("via-port")
	req.Target = "example.org:8443"
	check("via-sub-rule")
	rules[0].Enabled = false
	check(override)
	req.SubscriptionID = ""
	check("node-exit")
	req.NodeID = ""
	check("direct")
	req.InboundPort = 8443
	req.Target = "[2001:db8::5]:443"
	check("via-port")
	nodes[0].Port = 442
	req.NodeID = "n"
	req.InboundPort = 0
	check("node-exit")
	req.NodeID = ""
	req.InboundPort = 8443
	check("via-port")
}
func TestNormalizeRouteAndTestTarget(t *testing.T) {
	for _, test := range [][3]string{{"domain_suffix", "https://Docs.Example.ORG/a", "docs.example.org"}, {"domain_suffix", "*.example.org", "example.org"}, {"ip_cidr", "192.0.2.1", "192.0.2.1/32"}, {"ip_cidr", "2001:db8::2", "2001:db8::2/128"}, {"port", "00080", "80"}, {"port", "65536", ""}, {"port", "0", ""}, {"ip_cidr", "10.0.0.0/40", ""}, {"bad", "*", ""}, {"geosite", "../bad", ""}, {"domain_suffix", "https://user@example.org", ""}, {"domain_suffix", "https://", ""}} {
		r := model.RoutingRule{Name: "rule", Tier: "port", TargetIds: []string{"08443", "8443"}, MatchType: test[0], MatchValues: []string{test[1], test[1]}, OutboundTag: "direct"}
		err := Normalize(&r)
		if test[2] == "" {
			if err == nil {
				t.Error(test)
			}
			continue
		}
		if err != nil || len(r.MatchValues) != 1 || r.MatchValues[0] != test[2] || len(r.TargetIds) != 1 || r.TargetIds[0] != "8443" {
			t.Errorf("%+v %v", r, err)
		}
	}
	for _, s := range []string{"example.org:0", "demo.test:99999", "http://user@test.com", "[::1]:xxx", "   ", "a..com", "https://"} {
		if ValidTestTarget(s) {
			t.Error(s)
		}
	}
	for _, s := range []string{"example.org", "1.2.3.4:80", "[::1]:443", "2001:db8::1", "https://docs.example.org/test"} {
		if !ValidTestTarget(s) {
			t.Error(s)
		}
	}
}
