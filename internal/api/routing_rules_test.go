package api

import (
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouteOrderCRUDAndReset(t *testing.T) {
	st, h := testHandlerWithNode(t)
	const base = "/api/v1/routing/rules"
	nodes, _ := st.ListNodes()
	n := nodes[0]
	sub := model.Subscription{ID: "sub-a", Enabled: true, Name: "account", NodeIds: []string{n.ID}, Token: "sub-abc", RuleIds: []string{"third"}}
	if err := st.SaveSubscription(sub); err != nil {
		t.Fatal(err)
	}
	create := func(id, tier, tag string, ids ...string) {
		t.Helper()
		rule := model.RoutingRule{ID: id, Name: id, Tier: tier, Enabled: true, TargetIds: ids, MatchType: "ip_cidr", MatchValues: []string{"192.0.2.20"}, OutboundTag: tag}
		requestConfig(t, h, "POST", base, rule, 201)
	}
	create("first", "global", "block")
	create("second", "node", "block", n.ID)
	create("third", "subscription", "direct", sub.ID)
	check := func(id, want string) {
		t.Helper()
		resp := requestConfig(t, h, "POST", "/api/v1/routing/simulate", routing.SimulateRequest{NodeID: n.ID, SubscriptionID: sub.ID, Target: "192.0.2.20:443"}, 200)
		var result routing.SimulateResponse
		if json.Unmarshal(resp.Body.Bytes(), &result) != nil || len(result.Steps) == 0 || result.Steps[len(result.Steps)-1].RuleID != id || result.FinalOutbound != want {
			t.Fatalf("expected %s %s, got %+v", id, want, result)
		}
	}
	check("first", "block")
	requestConfig(t, h, "POST", base+"/third/move", map[string]string{"direction": "wrong"}, 400)
	requestConfig(t, h, "POST", base+"/third/move", map[string]string{"targetId": "first"}, 200)
	check("third", "direct")
	requestConfig(t, h, "POST", base+"/first/move", map[string]string{"direction": "up"}, 200)
	check("first", "block")
	requestConfig(t, h, "DELETE", base+"/first", nil, 200)
	check("third", "direct")
	requestConfig(t, h, "POST", base+"/reset", map[string]bool{"confirm": false}, 400)
	req := httptest.NewRequest("POST", base+"/reset", strings.NewReader(`{"confirm":true}`))
	req.Header.Set("Origin", "https://other.test")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	check("third", "direct")
	requestConfig(t, h, "POST", base+"/reset", map[string]bool{"confirm": true}, 200)
	rules, _ := st.ListRoutingRules()
	after, _ := st.GetSubscription(sub.ID)
	original, _ := st.GetNode(n.ID)
	if len(rules) != 1 || rules[0].ID != "rule-global-ads" || !rules[0].Enabled || after.Token != sub.Token || len(after.RuleIds) != 0 || original.Port != n.Port {
		t.Fatal("reset was not confined to routing")
	}
	for _, input := range []map[string]any{{"target": ""}, {"target": "example.org", "inboundPort": 65536}, {"target": "example.org:99999"}} {
		requestConfig(t, h, "POST", "/api/v1/routing/simulate", input, 400)
	}
}
