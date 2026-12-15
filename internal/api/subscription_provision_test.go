package api

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func TestCreateSubscriptionBatchAtomicAndIndependent(t *testing.T) {
	st, h := testHandlerWithNode(t)
	const route = "/api/v1/subscriptions/create-batch"
	rule := model.RoutingRule{ID: "r", Name: "restricted", Tier: "subscription", TargetIds: []string{"original"}}
	if err := st.SaveRoutingRule(rule); err != nil {
		t.Fatal(err)
	}
	base := model.Subscription{Name: "Team", Token: "old-token", ID: "old-id", UsedUpGB: 19, Group: " Lab ", NodeIds: []string{"node-1"}, RuleIds: []string{"r"}, QuotaPerCycleGB: 10, CyclePolicy: model.CycleResetPolicy{Enabled: true, IntervalDays: 30, CurrentCycle: 9, MaxCycles: 1}}
	create := func(count, status int) []model.Subscription {
		t.Helper()
		w := requestConfig(t, h, "POST", route, map[string]any{"count": count, "subscription": base}, status)
		if status != 201 {
			return nil
		}
		var items []model.Subscription
		if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	create(1, 400)
	create(51, 400)
	base.ExpiresAt = "2000-01-01"
	create(3, 400)
	base.ExpiresAt = ""
	base.NodeIds = []string{"bogus"}
	create(3, 400)
	base.NodeIds = []string{"node-1"}
	base.RuleIds = []string{"r", "rule-global-ads"}
	create(3, 400)
	check := func(count int) {
		t.Helper()
		items, e := st.ListSubscriptions()
		if e != nil || len(items) != count {
			t.Fatal("wrong number of subscriptions")
		}
		rules, e := st.ListRoutingRules()
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range rules {
			if r.ID == "r" && len(r.TargetIds) != count+1 {
				t.Fatal("partial rule bindings")
			}
		}
	}
	check(0)
	base.RuleIds = []string{"r"}
	items := create(3, 201)
	if len(items) != 3 || items[0].Name != "Team-01" || items[2].Name != "Team-03" {
		t.Fatal("unexpected batch numbering")
	}
	ids, tokens := map[string]bool{"old-id": true}, map[string]bool{"old-token": true}
	for _, v := range items {
		if ids[v.ID] || tokens[v.Token] || v.ID == "" || v.Token == "" || v.Group != "Lab" || !v.Enabled || v.UsedUpGB != 0 || v.CyclePolicy.CurrentCycle != 1 {
			t.Fatal("invalid new account")
		}
		ids[v.ID], tokens[v.Token] = true, true
	}
	create(4, 409)
	check(3)
	for _, p := range []map[string]any{{"id": items[0].ID, "name": "changed"}, {"token": items[0].Token, "name": "changed"}} {
		requestConfig(t, h, "POST", "/api/v1/subscriptions", p, 409)
	}
	first, e := st.GetSubscription(items[0].ID)
	if e != nil || first.Name != "Team-01" || first.Token != items[0].Token {
		t.Fatal("POST replaced an existing row")
	}
	check(3)
}

func TestBatchLineScopeAndRollback(t *testing.T) {
	st, h := testHandlerWithNode(t)
	for _, id := range []string{"extra", "disabled"} {
		if err := st.SaveNode(model.ProxyNode{ID: id, Tag: id, Protocol: "http", Port: 10990, Enabled: id == "extra"}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b", "untouched"} {
		if err := st.SaveSubscription(model.Subscription{ID: id, Name: id, Token: "token-" + id, UsedUpGB: 4, NodeIds: []string{"node-1"}, Enabled: true}); err != nil {
			t.Fatal(err)
		}
	}
	change := func(ids []string, op string, lines []string, status int) {
		t.Helper()
		requestConfig(t, h, "POST", "/api/v1/subscriptions/batch", map[string]any{"ids": ids, "nodeAction": op, "nodeIds": lines}, status)
	}
	check := func(id string, lines ...string) {
		t.Helper()
		s, err := st.GetSubscription(id)
		if err != nil || s.UsedUpGB != 4 || s.Token != "token-"+id || !slices.Equal(s.NodeIds, lines) {
			t.Fatalf("unexpected change to %s", id)
		}
	}
	pair := []string{"a", "b"}
	change(pair, "attach", []string{"extra", "missing"}, 400)
	change(pair, "attach", []string{"disabled"}, 400)
	change(pair, "attach", []string{"extra", "extra"}, 400)
	change([]string{"a"}, "attach", []string{"extra"}, 200)
	change(pair, "detach", []string{"node-1"}, 400)
	check("a", "node-1", "extra")
	check("b", "node-1")
	change(pair, "attach", []string{"extra"}, 200)
	change(pair, "attach", []string{"extra"}, 200)
	check("a", "node-1", "extra")
	check("b", "node-1", "extra")
	change(pair, "detach", []string{"extra"}, 200)
	check("a", "node-1")
	check("b", "node-1")
	check("untouched", "node-1")
	if n, err := st.GetNode("extra"); err != nil || n.Enabled {
		t.Fatal("last unlink failed to pause listener")
	}
}

func TestSubscriptionTemplateBackupAndValidation(t *testing.T) {
	st, h := testHandlerWithNode(t)
	const path = "/api/v1/settings"
	template := map[string]any{"name": "Trial", "days": 7, "quota": 2.5, "nodeIds": []string{"node-1"}, "token": "do-not-copy", "usedUpGB": 99}
	patch := func(templates []any, code int) {
		t.Helper()
		requestConfig(t, h, "PUT", path, map[string]any{"subscriptionTemplates": templates}, code)
	}
	patch([]any{template}, 200)
	patch([]any{template, template}, 400)
	template["days"] = -1
	patch([]any{template}, 400)
	raw, err := st.ExportBackupJSON()
	if err != nil || strings.Contains(string(raw), "do-not-copy") {
		t.Fatal("invalid template export")
	}
	other, _ := testConfigHandler(t)
	if err = other.ImportBackupJSON(raw); err != nil {
		t.Fatal(err)
	}
	cfg, err := other.GetSettings()
	if err != nil || len(cfg.SubscriptionTemplates) != 1 || cfg.SubscriptionTemplates[0].Days != 7 || cfg.SubscriptionTemplates[0].Quota != 2.5 {
		t.Fatal("template not restored")
	}
}

func TestSubscriberPrivacyAndFormatPicker(t *testing.T) {
	st, h := testHandlerWithNode(t)
	now := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	if e := st.SaveSubscription(model.Subscription{ID: "example", Name: "<img onerror=foo>", Token: "private-identifier", NodeIds: []string{"node-1"}, Enabled: true, ExpiresAt: now}); e != nil {
		t.Fatal(e)
	}
	r := requestConfig(t, h, "GET", "/sub/private-identifier?view=page", nil, 200)
	text := r.Body.String()
	if strings.Contains(text, "private-identifier") || strings.Contains(text, "<img") || strings.Contains(text, "https://") || r.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(r.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("subscriber page leaks secrets or loads external resources")
	}
	for _, part := range []string{"?target=clash", "?target=singbox", "?target=v2ray", "Android", "iOS", "Windows", "macOS", "Linux", now} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q", part)
		}
	}
}
