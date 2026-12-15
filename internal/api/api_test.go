package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/freenodes/ovpnbridge"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"github.com/openmili/openmili-vpn/internal/tgbot"
)

func TestAPIEndToEndWorkflow(t *testing.T) {
	dir := t.TempDir()
	st, initPass, err := store.Open(dir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	defer st.Close()

	cfg := config.DefaultConfig()
	cfg.DataDir = dir
	coreMgr := core.NewManager(st, "nonexistent-sing-box", 0)
	certMgr := certs.NewManager(dir)
	ovpn := ovpnbridge.NewTunnelBridge(dir)
	defer ovpn.StopAll()

	srv := NewServer(cfg, st, coreMgr, certMgr, ovpn, tgbot.NewNotifier(), nil)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/bootstrap")
	if err != nil {
		t.Fatalf("GET bootstrap: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", resp.StatusCode)
	}

	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": initPass})
	resp, err = http.Post(ts.URL+"/api/v1/auth/login", "application/json", bytes.NewReader(loginBody))
	if err != nil {
		t.Fatalf("POST login: %v", err)
	}
	var loginRes struct {
		Authenticated bool   `json:"authenticated"`
		Token         string `json:"token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&loginRes)
	_ = resp.Body.Close()
	if !loginRes.Authenticated || loginRes.Token == "" {
		t.Fatalf("login failed: %+v", loginRes)
	}

	client := ts.Client()
	doJSON := func(method, path string, body any) *http.Response {
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, r)
		req.Header.Set("Authorization", "Bearer "+loginRes.Token)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		return res
	}

	// No credentials, URLs or listeners exist before the first explicit create.
	for _, path := range []string{"/api/v1/bootstrap", "/api/v1/core/config-preview"} {
		resp := doJSON(http.MethodGet, path, nil)
		var state struct {
			Nodes, Subscriptions []json.RawMessage
			JSON                 string
		}
		err := json.NewDecoder(resp.Body).Decode(&state)
		_ = resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("fresh %s: %v (%d)", path, err, resp.StatusCode)
		}
		if path == "/api/v1/bootstrap" {
			if state.Nodes == nil || len(state.Nodes) != 0 || state.Subscriptions == nil || len(state.Subscriptions) != 0 {
				t.Fatal("expected empty node and subscription lists")
			}
		} else {
			var cfg struct{ Inbounds []json.RawMessage }
			if err := json.Unmarshal([]byte(state.JSON), &cfg); err != nil || cfg.Inbounds == nil || len(cfg.Inbounds) != 0 {
				t.Fatal("new panel should have no proxy listeners")
			}
		}
	}
	res := doJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"remark":   "Integration-REALITY",
		"protocol": "vless-reality",
		"ipStack":  "dual",
		"port":     24433,
	})
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 creating node, got %d", res.StatusCode)
	}
	var createdNode model.ProxyNode
	_ = json.NewDecoder(res.Body).Decode(&createdNode)
	_ = res.Body.Close()
	if createdNode.Credentials.PublicKey == "" || createdNode.Credentials.PrivateKey == "" {
		t.Fatalf("expected real X25519 keys, got %+v", createdNode.Credentials)
	}

	if subs, err := st.ListSubscriptions(); err != nil || len(subs) != 0 {
		t.Fatal("creating a node must not create a subscription")
	}
	res = doJSON(http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"name":    "TestSub",
		"nodeIds": []string{createdNode.ID},
	})
	var createdSub model.Subscription
	_ = json.NewDecoder(res.Body).Decode(&createdSub)
	_ = res.Body.Close()
	if createdSub.Token == "" {
		t.Fatal("expected generated subscription token")
	}

	subReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/sub/"+createdSub.Token, nil)
	subReq.Header.Set("User-Agent", "ClashMeta/2.10")
	subResp, err := client.Do(subReq)
	if err != nil {
		t.Fatalf("GET /sub: %v", err)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(subResp.Body)
	_ = subResp.Body.Close()
	if subResp.StatusCode != http.StatusOK || !strings.Contains(buf.String(), "Integration-REALITY") {
		t.Fatalf("unexpected /sub response (%d): %s", subResp.StatusCode, buf.String())
	}

	res = doJSON(http.MethodPost, "/api/v1/routing/simulate", map[string]string{
		"subscriptionId": createdSub.ID,
		"nodeId":         createdNode.ID,
		"target":         "ads.doubleclick.net:443",
	})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("simulate status: %d", res.StatusCode)
	}
	_ = res.Body.Close()

	res = doJSON(http.MethodGet, "/api/v1/core/config-preview", nil)
	var prev struct {
		JSON string `json:"json"`
	}
	_ = json.NewDecoder(res.Body).Decode(&prev)
	_ = res.Body.Close()
	if !strings.Contains(prev.JSON, "vless-24433") || !strings.Contains(prev.JSON, "sub:"+createdSub.ID) {
		t.Fatalf("compiled sing-box preview missing node or derived subscription user:\n%s", prev.JSON)
	}

	res = doJSON(http.MethodPost, "/api/v1/nodes", map[string]any{
		"remark":   "DupPort",
		"protocol": "socks5",
		"port":     24433,
	})
	_ = res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on duplicate port, got %d", res.StatusCode)
	}

	res = doJSON(http.MethodPost, "/api/v1/outbounds/custom", map[string]any{
		"tag":    "socks-exit-1",
		"name":   "MyProxy",
		"kind":   "socks5",
		"server": "198.51.100.10:1080",
		"credentials": map[string]string{
			"username": "u_test",
			"password": "p_secret",
		},
	})
	var obCreated model.OutboundItem
	_ = json.NewDecoder(res.Body).Decode(&obCreated)
	_ = res.Body.Close()
	if obCreated.ID == "" {
		t.Fatal("expected created custom outbound id")
	}
	obCreated.Server = "198.51.100.11:1080"
	res = doJSON(http.MethodPut, "/api/v1/outbounds/"+obCreated.ID, obCreated)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating outbound, got %d", res.StatusCode)
	}

	res = doJSON(http.MethodPost, "/api/v1/routing/rules", map[string]any{
		"name":        "OpenAI Node Rule",
		"enabled":     true,
		"tier":        "node",
		"matchType":   "domain_suffix",
		"matchValues": []string{"openai.com"},
		"outboundTag": "socks-exit-1",
	})
	var ruleCreated model.RoutingRule
	_ = json.NewDecoder(res.Body).Decode(&ruleCreated)
	_ = res.Body.Close()
	createdNode.RuleIds = []string{ruleCreated.ID}
	res = doJSON(http.MethodPut, "/api/v1/nodes/"+createdNode.ID, createdNode)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 syncing node rules, got %d", res.StatusCode)
	}
	ruleCreated.Name = "OpenAI Updated Rule"
	res = doJSON(http.MethodPut, "/api/v1/routing/rules/"+ruleCreated.ID, ruleCreated)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 updating rule, got %d", res.StatusCode)
	}

	res = doJSON(http.MethodPut, "/api/v1/settings", map[string]any{
		"customShareHost": "edge.openmili.example",
		"showMarketplace": false,
	})
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 setting customShareHost, got %d", res.StatusCode)
	}
	aliasResp, err := http.Get(ts.URL + "/sub/" + createdSub.Token + "?target=clash&ip=ipv4")
	if err != nil {
		t.Fatalf("GET /sub alias: %v", err)
	}
	aliasBody, _ := io.ReadAll(aliasResp.Body)
	_ = aliasResp.Body.Close()
	if aliasResp.StatusCode != http.StatusOK || !strings.Contains(string(aliasBody), "edge.openmili.example") {
		t.Fatalf("expected 200 with customShareHost in /sub, got %d: %s", aliasResp.StatusCode, string(aliasBody))
	}
	res = doJSON(http.MethodGet, "/api/v1/core/config-preview", nil)
	_ = json.NewDecoder(res.Body).Decode(&prev)
	_ = res.Body.Close()
	if !strings.Contains(prev.JSON, "p_secret") || !strings.Contains(prev.JSON, "198.51.100.11") {
		t.Fatalf("expected updated outbound credentials in config-preview:\n%s", prev.JSON)
	}
}
