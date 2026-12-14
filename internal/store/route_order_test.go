package store

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
	"testing"
)

func TestLegacyRouteOrderMigrationAndBackup(t *testing.T) {
	folder := t.TempDir()
	s, _, e := Open(folder)
	if e != nil {
		t.Fatal(e)
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ob := "dedicated"
	check(s.SaveNode(model.ProxyNode{ID: "legacy-node", Port: 4443, OutboundTag: "node-exit", Enabled: true}))
	check(s.SaveSubscription(model.Subscription{ID: "legacy-sub", Token: "t", Enabled: true, NodeIds: []string{"legacy-node"}, OverrideOutboundTag: &ob}))
	check(s.SaveRoutingRule(model.RoutingRule{ID: "sub", Priority: 9, Name: "sub rule", Tier: "subscription", TargetIds: []string{"legacy-sub"}, Enabled: true, MatchType: "port", MatchValues: []string{"80"}, OutboundTag: "direct", HitCount: 98}))
	check(s.SaveRoutingRule(model.RoutingRule{ID: "node", Priority: 1, Name: "node rule", Tier: "node", TargetIds: []string{"legacy-node"}, Enabled: true, MatchType: "final", OutboundTag: "block"}))
	_, e = s.db.Exec(`DELETE FROM meta WHERE key='route_order'`)
	check(e)
	check(s.Close())
	s, _, e = Open(folder)
	check(e)
	defer s.Close()
	rules, e := s.ListRoutingRules()
	check(e)
	if len(rules) != 3 || rules[0].ID != "sub" || rules[0].HitCount != 98 || rules[1].AfterDefaults != 1 || rules[2].AfterDefaults != 2 {
		t.Fatal(rules)
	}
	nodes, e := s.ListNodes()
	check(e)
	subs, e := s.ListSubscriptions()
	check(e)
	req := routing.SimulateRequest{NodeID: "legacy-node", SubscriptionID: "legacy-sub", Target: "example.org"}
	if got := routing.Simulate(req, nodes, subs, rules); got.FinalOutbound != ob {
		t.Fatal(got)
	}
	rules[0], rules[1] = rules[1], rules[0]
	rules[0].AfterDefaults = 0
	rules[0].Priority = 1
	rules[1].Priority = 2
	check(s.SaveRoutingPriorities(rules))
	check(s.migrateRouteOrder())
	backup, e := s.ExportBackupJSON()
	check(e)
	_, e = s.ResetRoutingRules()
	check(e)
	check(s.ImportBackupJSON(backup))
	rules, e = s.ListRoutingRules()
	check(e)
	if rules[0].ID != "node" || routing.Simulate(req, nodes, subs, rules).FinalOutbound != "block" {
		t.Fatal("new order lost after restore", rules)
	}
}
