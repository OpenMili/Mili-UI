package api

import (
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
	"testing"
)

func TestDisabledRuleHasNoRuntimeEffectUntilEnabled(t *testing.T) {
	st, h := testConfigHandler(t)
	const base = "/api/v1/routing/rules"
	draft := model.RoutingRule{ID: "preview", Name: "test draft", Tier: "global", MatchType: "ip_cidr", MatchValues: []string{"10.0.0.0/8"}, OutboundTag: "block"}
	before, err := st.ListRoutingRules()
	if err != nil {
		t.Fatal(err)
	}
	created := requestConfig(t, h, "POST", base, draft, 201)
	if created.Header().Get("X-OpenMili-Core-Status") != "" {
		t.Fatal("saving a disabled draft reloaded the core")
	}
	draft.Name = "edit draft"
	requestConfig(t, h, "POST", base, draft, 409)
	after, err := st.ListRoutingRules()
	if err != nil || len(after) != len(before)+1 || after[len(after)-1].Name != "test draft" {
		t.Fatal("duplicate write replaced an existing rule")
	}
	updated := requestConfig(t, h, "PUT", base+"/preview", draft, 200)
	if updated.Header().Get("X-OpenMili-Core-Status") != "" {
		t.Fatal("editing disabled draft reloaded the core")
	}
	test := func(want string) {
		t.Helper()
		r := requestConfig(t, h, "POST", "/api/v1/routing/simulate", map[string]string{"target": "10.50.2.3"}, 200)
		var result routing.SimulateResponse
		if json.Unmarshal(r.Body.Bytes(), &result) != nil || result.FinalOutbound != want {
			t.Fatalf("expected %s, got %+v", want, result)
		}
	}
	test("direct")
	enabled := requestConfig(t, h, "POST", base+"/preview/toggle", nil, 200)
	if enabled.Header().Get("X-OpenMili-Core-Status") == "" {
		t.Fatal("enabling did not trigger apply")
	}
	test("block")
	requestConfig(t, h, "POST", base+"/preview/toggle", nil, 200)
	test("direct")
}

func TestCoreLogsClearReturnsEmptyList(t *testing.T) {
	_, h := testConfigHandler(t)
	const base = "/api/v1/logs"
	requestConfig(t, h, "DELETE", base, nil, 200)
	r := requestConfig(t, h, "GET", base, nil, 200)
	var result []model.CoreLogEntry
	if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil || result == nil || len(result) != 0 || r.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected snapshot after clear %s", r.Body.String())
	}
}
