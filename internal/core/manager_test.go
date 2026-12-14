package core

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
)

func testSingBox(t *testing.T) string {
	t.Helper()
	bin := os.Getenv("OPENMILI_TEST_SINGBOX")
	if bin == "" {
		t.Skip("set OPENMILI_TEST_SINGBOX to run the real sing-box validation")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("OPENMILI_TEST_SINGBOX must be an absolute path")
	}
	return bin
}

func TestSingBoxProtocolMatrix(t *testing.T) {
	bin := testSingBox(t)
	for _, protocol := range []string{"vless-reality", "hysteria2", "trojan", "vmess", "shadowsocks-2022", "socks5", "http"} {
		t.Run(protocol, func(t *testing.T) {
			dir := t.TempDir()
			st, _, err := store.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			node := model.ProxyNode{ID: "test-node", Protocol: protocol, Port: 23456, Enabled: true}
			if err := inbound.FillNodeDefaults(&node, "127.0.0.1", nil); err != nil {
				t.Fatal(err)
			}
			if err := st.SaveNode(node); err != nil {
				t.Fatal(err)
			}
			sub := model.Subscription{ID: "test-sub", Token: inbound.RandomHex(16), Enabled: true, NodeIds: []string{node.ID}}
			if err := st.SaveSubscription(sub); err != nil {
				t.Fatal(err)
			}
			checked, err := NewManager(st, bin, 0).CheckCurrent()
			if err != nil || !checked {
				t.Fatalf("sing-box rejected %s configuration: %v", protocol, err)
			}
		})
	}
}

func TestReloadKeepsPublishedConfigurationOnValidationFailure(t *testing.T) {
	bin := testSingBox(t)
	dir := t.TempDir()
	st, _, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	dry := NewManager(st, "sing-box-audit-missing-binary", 0)
	if err := dry.Reload(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sing-box", "config.json")
	if err := os.Rename(filepath.Join(dir, "sing-box", "config.preview.json"), path); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.LogLevel = "invalid-log-level"
	if err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(st, bin, 0)
	if !mgr.binaryFound {
		t.Fatal("sing-box binary not found")
	}
	defer mgr.Stop()
	if err := mgr.Reload(); err == nil {
		t.Fatal("invalid candidate was accepted")
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(current, original) {
		t.Fatalf("rejected candidate changed the published configuration: %v", err)
	}
	candidates, err := filepath.Glob(filepath.Join(dir, "sing-box", "config-*.json.tmp"))
	if err != nil || len(candidates) != 0 {
		t.Fatalf("staged configurations remaining: %v, %v", candidates, err)
	}
}

func TestCloseConnectionKeepsSnapshotOnCoreError(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusServiceUnavailable)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/connections/connection-1" {
			http.Error(w, fmt.Sprintf("unexpected request: %s %s", r.Method, r.URL.Path), http.StatusBadRequest)
			return
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer server.Close()
	_, portString, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}
	mgr := &Manager{running: true, clashAPIPort: port, connections: []model.LiveConnection{{ID: "connection-1"}}}
	if err := mgr.CloseConnection(context.Background(), "connection-1"); err == nil || len(mgr.ListConnections()) != 1 {
		t.Fatal("failed core operation should keep the connection snapshot")
	}
	status.Store(http.StatusNoContent)
	if err := mgr.CloseConnection(context.Background(), "connection-1"); err != nil || len(mgr.ListConnections()) != 0 {
		t.Fatalf("successful core operation should clear the connection: %v", err)
	}
}
