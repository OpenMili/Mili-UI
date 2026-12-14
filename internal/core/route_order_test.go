package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/routing"
)

func TestRouteAutoExitsWithLiveCoreCheck(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	m := NewManager(st, bin, loopbackPort(t))
	for _, name := range []string{"first", "second"} {
		if err := st.SaveOutbound(model.OutboundItem{ID: name, Tag: name, Kind: "http", Server: "127.0.0.1:12345", Source: "custom"}); err != nil {
			t.Fatal(err)
		}
	}
	for i, domain := range []string{"example.com", "example.org"} {
		rule := model.RoutingRule{ID: domain, Name: domain, Tier: "global", Priority: i + 1, Enabled: true, MatchType: "domain_suffix", MatchValues: []string{domain}, OutboundTags: []string{"first", "second"}}
		if i == 1 {
			rule.OutboundTags = []string{"second", "first"}
		}
		if err := routing.Normalize(&rule); err != nil {
			t.Fatal(err)
		}
		if err := st.SaveRoutingRule(rule); err != nil {
			t.Fatal(err)
		}
	}
	for count := 2; count >= 0; count-- {
		raw, e := m.CompileCurrent()
		if e != nil {
			t.Fatal(e)
		}
		var doc struct {
			Outbounds []struct {
				Type, Tag string
				Outbounds []string
			}
			Route struct {
				Rules []struct{ Outbound, Action string }
			}
		}
		if e = json.Unmarshal(raw, &doc); e != nil {
			t.Fatal(e)
		}
		groups, tag := 0, ""
		for _, ob := range doc.Outbounds {
			if ob.Type == "urltest" {
				groups++
				tag = ob.Tag
				if len(ob.Outbounds) != count {
					t.Fatal(ob)
				}
			}
		}
		if len(doc.Route.Rules) != 2 || groups != min(1, count) {
			t.Fatalf("invalid group or route count: %+v", doc)
		}
		for _, r := range doc.Route.Rules {
			if count > 0 && r.Outbound != tag || count == 0 && r.Outbound != "block" && r.Action != "reject" {
				t.Fatalf("incorrect fallback %+v", r)
			}
		}
		if ok, err := m.CheckCurrent(); err != nil || !ok {
			t.Fatalf("%d exits: %v", count, err)
		}
		if count > 0 {
			if e := st.DeleteOutbound([]string{"second", "first"}[count-1]); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestOrderedRulesWithLiveCoreCheck(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	port := loopbackPort(t)
	n := model.ProxyNode{ID: "n", Tag: "local", Protocol: "http", Port: port, Listen: "127.0.0.1", Enabled: true}
	if e := st.SaveNode(n); e != nil {
		t.Fatal(e)
	}
	list := []model.RoutingRule{
		{ID: "port", Priority: 1, Tier: "port", TargetIds: []string{strconv.Itoa(port)}, Enabled: true, MatchType: "port", MatchValues: []string{"80", "443"}, OutboundTag: "block"},
		{ID: "all", Priority: 2, Tier: "global", Enabled: true, MatchType: "final", MatchValues: []string{"*"}, OutboundTag: "direct"},
	}
	for _, r := range list {
		if e := st.SaveRoutingRule(r); e != nil {
			t.Fatal(e)
		}
	}
	m := NewManager(st, bin, loopbackPort(t))
	if ok, err := m.CheckCurrent(); err != nil || !ok {
		t.Fatalf("sing-box check: %v", err)
	}
	index := counterIndex(list, map[string]model.ProxyNode{"local": n})
	if index[matchKey{"node", "local", "port=[80 443]", "block"}] != "port" {
		t.Fatal(index)
	}
}

// The only traffic in this test stays on loopback. Prove that the first hit
// actually changes when a global rule crosses an inbound port rule.
func TestLiveCoreAndSimulationFollowReorder(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	n := model.ProxyNode{ID: "n", Tag: "local", Protocol: "http", Port: loopbackPort(t), IPStack: "v4", Listen: "127.0.0.1", Enabled: true}
	if e := st.SaveNode(n); e != nil {
		t.Fatal(e)
	}
	dst := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Route-Test", "arrived")
		w.WriteHeader(204)
	}))
	defer dst.Close()
	list := []model.RoutingRule{
		{ID: "entry", Tier: "port", TargetIds: []string{strconv.Itoa(n.Port)}, Enabled: true, MatchType: "ip_cidr", MatchValues: []string{"127.0.0.1/32"}, OutboundTag: "block"},
		{ID: "any", Tier: "global", Enabled: true, MatchType: "ip_cidr", MatchValues: []string{"127.0.0.1/32"}, OutboundTag: "direct"},
	}
	proxy, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", n.Port))
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}, Timeout: 3 * time.Second}
	m := NewManager(st, bin, loopbackPort(t))
	defer m.Stop()
	for _, allow := range []bool{true, false, true} {
		if allow {
			list[0].Priority, list[1].Priority = 2, 1
		} else {
			list[0].Priority, list[1].Priority = 1, 2
		}
		for _, r := range list {
			if e := st.SaveRoutingRule(r); e != nil {
				t.Fatal(e)
			}
		}
		if err := m.Reload(); err != nil {
			t.Fatal(err)
		}
		sim := routing.Simulate(routing.SimulateRequest{NodeID: n.ID, Target: dst.URL}, []model.ProxyNode{n}, nil, list)
		resp, err := client.Get(dst.URL)
		arrived := false
		if err == nil {
			arrived = resp.Header.Get("X-Route-Test") == "arrived"
			resp.Body.Close()
		}
		if arrived != allow || (sim.FinalOutbound == "direct") != allow {
			t.Fatalf("expected allowed=%v, got %v, simulated %+v err=%v", allow, arrived, sim, err)
		}
	}
}
