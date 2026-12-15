package api

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestMultiExitSelectionAndSimulation(t *testing.T) {
	st, h := testConfigHandler(t)
	const base = "/api/v1/routing/rules"
	for _, name := range []string{"left", "right"} {
		if err := st.SaveOutbound(model.OutboundItem{ID: name, Tag: name, Kind: "http", Server: "127.0.0.1:12345", Source: "custom"}); err != nil {
			t.Fatal(err)
		}
	}
	group := model.OutboundItem{ID: "g", Tag: "group", Kind: "urltest", Source: "custom", Members: []string{"left", "right"}}
	if err := st.SaveOutbound(group); err != nil {
		t.Fatal(err)
	}
	rule := model.RoutingRule{ID: "choice", Name: "choice", Tier: "global", Enabled: true, MatchType: "ip_cidr", MatchValues: []string{"192.0.2.88"}}
	for _, invalid := range [][]string{{"left"}, {"left", "left"}, {"left", "direct"}, {"block", "left"}, {"left", "gone"}, {"right", "group"}} {
		rule.OutboundTags = invalid
		requestConfig(t, h, "POST", base, rule, 400)
	}
	rule.OutboundTags = []string{"left", "right"}
	requestConfig(t, h, "POST", base, rule, 201)
	check := func(count int) {
		t.Helper()
		var result struct {
			FinalOutbound string
			OutboundTags  []string
		}
		w := requestConfig(t, h, "POST", "/api/v1/routing/simulate", map[string]string{"target": "192.0.2.88"}, 200)
		if json.Unmarshal(w.Body.Bytes(), &result) != nil || len(result.OutboundTags) != count || (result.FinalOutbound == "block") != (count == 0) {
			t.Fatal(result)
		}
	}
	check(2)
	if err := st.DeleteOutbound("right"); err != nil {
		t.Fatal(err)
	}
	check(1)
	if err := st.DeleteOutbound("left"); err != nil {
		t.Fatal(err)
	}
	check(0)
	requestConfig(t, h, "POST", base+"/batch", store.RouteBatch{Action: "outbound", IDs: []string{"choice"}, OutboundTag: "direct"}, 200)
	list, _ := st.ListRoutingRules()
	if len(list) != 2 || len(list[1].OutboundTags) != 0 || list[1].OutboundTag != "direct" {
		t.Fatal(list)
	}
}

func TestBatchRulesAtomicAndOrdered(t *testing.T) {
	st, h := testHandlerWithNode(t)
	const path = "/api/v1/routing/rules/batch"
	post := func(b store.RouteBatch, status int, apply bool) store.RouteBatchResult {
		t.Helper()
		w := requestConfig(t, h, "POST", path, b, status)
		if (w.Header().Get("X-OpenMili-Core-Status") != "") != apply {
			t.Fatalf("wrong reload status: %v", w.Header())
		}
		var result store.RouteBatchResult
		if status == 200 && json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal(w.Body.String())
		}
		return result
	}
	first := model.RoutingRule{ID: "rule-global-ads", Name: "Example", Priority: -1, HitCount: 99, AfterDefaults: 2, Tier: "node", TargetIds: []string{"node-1"}, MatchType: "domain_suffix", MatchValues: []string{"example.org", "a.test"}, OutboundTag: "direct"}
	second := model.RoutingRule{Name: "Port", Tier: "port", TargetIds: []string{"8443"}, MatchType: "port", MatchValues: []string{"443"}, OutboundTag: "block"}
	bad := second
	bad.TargetIds = []string{"65536"}
	create := func(items ...model.RoutingRule) store.RouteBatch {
		return store.RouteBatch{Action: "create", Rules: items}
	}
	post(create(first, bad), 400, false)
	bad = second
	bad.OutboundTag = "missing"
	post(create(first, bad), 400, false)
	bad = first
	bad.TargetIds = []string{"stale"}
	post(create(second, bad), 400, false)
	if list, e := st.ListRoutingRules(); e != nil || len(list) != 1 {
		t.Fatal("partial create", list, e)
	}
	dup := first
	dup.MatchValues = []string{"A.TEST", "example.org"}
	dup.OutboundTag = "block"
	result := post(create(first, dup, second), 200, false)
	if result.Changed != 2 || result.Skipped != 1 || len(result.Rules) != 3 {
		t.Fatal(result)
	}
	a, b := result.Rules[1], result.Rules[2]
	ids := []string{a.ID, b.ID}
	if a.ID == first.ID || a.ID == b.ID || a.HitCount != 0 || a.AfterDefaults != 0 || a.Priority != 2 || b.Priority != 3 || a.OutboundTag != "direct" || b.OutboundTag != "block" {
		t.Fatal(result)
	}
	if got := post(create(dup, first, second), 200, false); got.Skipped != 3 || got.Changed != 0 {
		t.Fatal(got)
	}
	for _, request := range []store.RouteBatch{{Action: "enable"}, {Action: "delete", IDs: ids}, {Action: "disable", IDs: []string{a.ID, a.ID}}, {Action: "delete", IDs: ids, Confirm: true, Rules: []model.RoutingRule{first}}, {Action: "unknown", IDs: ids}, {Action: "outbound", IDs: ids, OutboundTag: "deleted"}} {
		post(request, 400, false)
	}
	post(store.RouteBatch{Action: "enable", IDs: []string{a.ID, "missing"}}, 404, false)
	if list, _ := st.ListRoutingRules(); list[1].Enabled {
		t.Fatal("partially enabled stale selection")
	}
	result = post(store.RouteBatch{Action: "enable", IDs: ids}, 200, true)
	if result.Changed != 2 || !result.Rules[1].Enabled || !result.Rules[2].Enabled {
		t.Fatal(result)
	}
	post(store.RouteBatch{Action: "enable", IDs: ids}, 200, false)
	result = post(store.RouteBatch{Action: "outbound", IDs: ids, OutboundTag: "block"}, 200, true)
	if result.Changed != 1 || result.Rules[1].OutboundTag != "block" || result.Rules[1].ID != a.ID {
		t.Fatal(result)
	}
	result = post(store.RouteBatch{Action: "disable", IDs: ids}, 200, true)
	if result.Changed != 2 || result.Rules[2].Enabled || !result.Rules[0].Enabled {
		t.Fatal(result)
	}
	node, _ := st.GetNode("node-1")
	node.RuleIds = []string{a.ID, "other", b.ID}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	post(store.RouteBatch{Action: "delete", IDs: []string{a.ID, "stale"}, Confirm: true}, 404, false)
	if list, _ := st.ListRoutingRules(); len(list) != 3 {
		t.Fatal("partially deleted stale selection")
	}
	result = post(store.RouteBatch{Action: "delete", IDs: ids, Confirm: true}, 200, false)
	node, _ = st.GetNode("node-1")
	if !slices.Equal(node.RuleIds, []string{"other"}) || len(result.Rules) != 1 || result.Changed != 2 {
		t.Fatal("unrelated bindings changed", node.RuleIds, result)
	}
	result = post(store.RouteBatch{Action: "delete", IDs: []string{"rule-global-ads"}, Confirm: true}, 200, true)
	if result.Rules == nil || len(result.Rules) != 0 {
		t.Fatal("empty list should be []")
	}
	req := httptest.NewRequest("POST", path, strings.NewReader(`{"action":"create"}`))
	req.Header.Set("Origin", "https://external.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}
