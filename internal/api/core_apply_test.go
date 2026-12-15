package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/auth"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
)

func testConfigHandler(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cfg := config.DefaultConfig()
	cfg.DevNoAuth = true
	return st, NewServer(cfg, st, core.NewManager(st, "sing-box-fixture-unavailable", 0), nil, nil, nil, nil).Handler()
}

// Only tests that need a pre-existing line request this fixture.
func testHandlerWithNode(t *testing.T) (*store.Store, http.Handler) {
	t.Helper()
	st, h := testConfigHandler(t)
	node := model.ProxyNode{ID: "node-1", Tag: "fixture-node", Protocol: "vless-reality", Port: 24443, IPStack: "v4", Listen: "127.0.0.1", Enabled: true, OutboundTag: "direct"}
	if err := inbound.FillNodeDefaults(&node, "127.0.0.1", nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	return st, h
}

func requestConfig(t *testing.T, handler http.Handler, method, route string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(method, route, bytes.NewReader(raw))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != want {
		t.Fatalf("%s %s HTTP %d: %s", method, route, response.Code, response.Body.String())
	}
	return response
}

func TestOutboundDeletionKeepsReferenceAndBlocksSimulation(t *testing.T) {
	st, handler := testConfigHandler(t)
	requestConfig(t, handler, http.MethodPost, "/api/v1/nodes", map[string]any{"port": 23476, "outboundTag": "unavailable"}, http.StatusBadRequest)
	response := requestConfig(t, handler, http.MethodPost, "/api/v1/outbounds/custom", map[string]any{
		"tag": "test-exit", "kind": "socks5", "server": "127.0.0.1:1080",
	}, http.StatusCreated)
	var outbound model.OutboundItem
	if err := json.Unmarshal(response.Body.Bytes(), &outbound); err != nil {
		t.Fatal(err)
	}
	response = requestConfig(t, handler, http.MethodPost, "/api/v1/nodes", map[string]any{"port": 23476, "outboundTag": outbound.Tag}, http.StatusCreated)
	var node model.ProxyNode
	if err := json.Unmarshal(response.Body.Bytes(), &node); err != nil {
		t.Fatal(err)
	}
	requestConfig(t, handler, http.MethodDelete, "/api/v1/outbounds/"+outbound.ID, nil, http.StatusOK)
	updated, err := st.GetNode(node.ID)
	if err != nil || updated.OutboundTag != outbound.Tag {
		t.Fatal("removed outbound was silently replaced")
	}
	response = requestConfig(t, handler, http.MethodPost, "/api/v1/routing/simulate", map[string]string{"nodeId": node.ID, "target": "demo.example:443"}, http.StatusOK)
	var result struct{ FinalOutbound string }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.FinalOutbound != "block" {
		t.Fatal("simulation did not block unavailable target")
	}
}

func TestFirstNodeCannotReplacePanelOrCoreListeners(t *testing.T) {
	st, _ := testConfigHandler(t)
	cfg := config.DefaultConfig()
	cfg.DevNoAuth, cfg.Listen, cfg.TLSListen = true, "127.0.0.1:34567", "[::]:9443"
	handler := NewServer(cfg, st, core.NewManager(st, "sing-box-fixture-unavailable", 0), nil, nil, nil, nil).Handler()
	for _, port := range []int{34567, 9443, cfg.ClashAPIPort} {
		requestConfig(t, handler, http.MethodPost, "/api/v1/nodes", map[string]any{"port": port, "protocol": "http"}, http.StatusConflict)
	}
	if nodes, err := st.ListNodes(); err != nil || len(nodes) > 0 {
		t.Fatal("reserved port left an unwanted node")
	}
}

func TestBootstrapIncludesActiveHTTPSPort(t *testing.T) {
	st, _ := testConfigHandler(t)
	cfg := config.DefaultConfig()
	cfg.DevNoAuth, cfg.TLSListen = true, ":9443"
	handler := NewServer(cfg, st, core.NewManager(st, "sing-box-fixture-unavailable", 0), nil, nil, nil, nil).Handler()
	response := requestConfig(t, handler, http.MethodGet, "/api/v1/bootstrap", nil, http.StatusOK)
	var snapshot model.PanelSnapshot
	if err := json.Unmarshal(response.Body.Bytes(), &snapshot); err != nil || snapshot.HTTPSPort != "9443" {
		t.Fatal("missing active HTTPS port", err)
	}
}

func TestTwoFactorEnrollmentRequiresProof(t *testing.T) {
	st, handler := testConfigHandler(t)
	const route = "/api/v1/settings"
	requestConfig(t, handler, http.MethodPut, route, map[string]any{"twoFactorEnabled": true, "totpCode": "invalid"}, http.StatusBadRequest)
	settings, err := st.GetSettings()
	if err != nil || settings.TwoFactorEnabled {
		t.Fatal("invalid enrollment activated 2FA")
	}
	code, err := auth.GenerateTOTP(settings.TwoFactorSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	result := requestConfig(t, handler, http.MethodPut, route, map[string]any{"twoFactorEnabled": true, "totpCode": code}, http.StatusOK)
	var updated model.PanelSettings
	if err := json.Unmarshal(result.Body.Bytes(), &updated); err != nil || !updated.TwoFactorEnabled || updated.TwoFactorSecret != "" {
		t.Fatal("incorrect enrollment response")
	}
	requestConfig(t, handler, http.MethodPut, route, map[string]any{"language": "zh-CN"}, http.StatusOK)
}

func TestNodeBatchAtomicAndScoped(t *testing.T) {
	st, handler := testConfigHandler(t)
	const route = "/api/v1/nodes/batch"
	for i, id := range []string{"one", "two"} {
		requestConfig(t, handler, http.MethodPost, "/api/v1/nodes", map[string]any{"id": id, "port": 24310 + i, "remark": id}, http.StatusCreated)
	}
	before, err := st.GetNode("one")
	if err != nil || !before.Enabled {
		t.Fatal("missing enabled fixture", err)
	}
	for _, body := range []map[string]any{
		{"ids": []string{"one"}},
		{"ids": []string{"one", "one"}, "enabled": false},
		{"ids": []string{"one"}, "outboundTag": "missing"},
	} {
		requestConfig(t, handler, http.MethodPost, route, body, http.StatusBadRequest)
	}
	requestConfig(t, handler, http.MethodPost, route, map[string]any{"ids": []string{"one", "missing"}, "enabled": false}, http.StatusNotFound)
	after, err := st.GetNode("one")
	if err != nil || !after.Enabled {
		t.Fatal("partial batch commit")
	}
	body := map[string]any{"ids": []string{"one", "two"}, "enabled": false, "outboundTag": "block"}
	for i := 0; i < 2; i++ {
		res := requestConfig(t, handler, http.MethodPost, route, body, http.StatusOK)
		var nodes []model.ProxyNode
		if err := json.Unmarshal(res.Body.Bytes(), &nodes); err != nil || len(nodes) != 2 {
			t.Fatal("bad batch response", err)
		}
		for _, n := range nodes {
			if n.Enabled || n.OutboundTag != "block" || n.Credentials.PrivateKey != "" {
				t.Fatal("incorrect batch result")
			}
		}
		if (res.Header().Get("X-OpenMili-Core-Status") != "") != (i == 0) {
			t.Fatal("unexpected apply on unchanged batch")
		}
	}
	after, err = st.GetNode("one")
	if err != nil || after.Credentials != before.Credentials || after.Remark != before.Remark || after.Port != before.Port {
		t.Fatal("unrelated node fields changed")
	}
}

func TestSavedConfigurationReportsFailedCoreApply(t *testing.T) {
	st, handler := testConfigHandler(t)
	if err := st.SaveNode(model.ProxyNode{ID: "incomplete-old-node", Tag: "incomplete-old-node", Protocol: "socks5", Port: 20013, Enabled: true, Credentials: model.NodeCredentials{AuthEnabled: true}}); err != nil {
		t.Fatal(err)
	}
	response := requestConfig(t, handler, http.MethodPost, "/api/v1/nodes", map[string]any{"id": "pending-node", "port": 23476}, http.StatusServiceUnavailable)
	var status struct{ Saved, Applied bool }
	if err := json.Unmarshal(response.Body.Bytes(), &status); err != nil || !status.Saved || status.Applied {
		t.Fatal("pending apply status was not exposed")
	}
	if _, err := st.GetNode("pending-node"); err != nil {
		t.Fatal("saved desired configuration was lost")
	}
}
