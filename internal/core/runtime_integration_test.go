package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"github.com/openmili/openmili-vpn/internal/sub"
)

func runtimeStore(t *testing.T) *store.Store {
	t.Helper()
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	rules, err := st.ListRoutingRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		if err := st.DeleteRoutingRule(r.ID); err != nil {
			t.Fatal(err)
		}
	}
	sets, err := st.ListRuleSets()
	if err != nil {
		t.Fatal(err)
	}
	for _, rs := range sets {
		if err := st.DeleteRuleSet(rs.ID); err != nil {
			t.Fatal(err)
		}
	}
	nodes, err := st.ListNodes()
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range nodes {
		if err := st.DeleteNode(node.ID); err != nil {
			t.Fatal(err)
		}
	}
	subscriptions, err := st.ListSubscriptions()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range subscriptions {
		if err := st.DeleteSubscription(item.ID); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func reserveLoopback(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listener
}

func loopbackPort(t *testing.T) int {
	t.Helper()
	listener := reserveLoopback(t)
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

func TestReloadRestoresPreviousCoreAfterBindFailure(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	occupied := reserveLoopback(t)
	defer occupied.Close()
	node := model.ProxyNode{ID: "rollback-node", Tag: "rollback-node", Protocol: "http", Enabled: true, Listen: "127.0.0.1", IPStack: "v4", Port: loopbackPort(t)}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(st, bin, loopbackPort(t))
	t.Cleanup(mgr.Stop)
	if err := mgr.Reload(); err != nil {
		t.Fatalf("initial reload: %v, logs=%+v", err, mgr.ListLogs())
	}
	path := filepath.Join(st.DataDir(), "sing-box", "config.json")
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	oldPort := node.Port
	node.Port = occupied.Addr().(*net.TCPAddr).Port
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Reload(); err == nil {
		t.Fatal("candidate unexpectedly started on occupied port")
	}
	if mgr.ApplyStatus() != "pending" || !mgr.CollectHostStatus().CoreRunning {
		t.Fatalf("previous core did not resume: %+v", mgr.ListLogs())
	}
	now, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(old, now) {
		t.Fatalf("last known good configuration changed: %v", err)
	}
	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", oldPort), time.Second)
	if err != nil {
		t.Fatalf("old inbound did not recover: %v", err)
	}
	_ = conn.Close()
}

// A sequential ephemeral allocator can stay inside a long Windows reservation
// for the other protocol. Sample independent local candidates and require both binds.
func dualLoopbackPort(t *testing.T) int {
	t.Helper()
	var lastErr error
	for attempt := 0; attempt < 32; attempt++ {
		port := 10000 + rand.IntN(55000)
		address := fmt.Sprintf("127.0.0.1:%d", port)
		tcp, err := net.Listen("tcp4", address)
		if err != nil {
			lastErr = err
			continue
		}
		udp, err := net.ListenPacket("udp4", address)
		_ = tcp.Close()
		if err == nil {
			_ = udp.Close()
			return port
		}
		lastErr = err
	}
	t.Fatalf("no shared TCP/UDP test port available on loopback: %v", lastErr)
	return 0
}

func TestSS2022SubscriptionAndNodeHandshakes(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	node := model.ProxyNode{ID: "ss-node", Tag: "ss-node", Protocol: "shadowsocks-2022", Enabled: true, Port: dualLoopbackPort(t), IPStack: "v4"}
	if err := inbound.FillNodeDefaults(&node, "127.0.0.1", nil); err != nil {
		t.Fatal(err)
	}
	node.Listen = "127.0.0.1"
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(st, bin, loopbackPort(t))
	t.Cleanup(mgr.Stop)
	if err := mgr.Reload(); err != nil {
		t.Fatalf("single-user reload: %v, logs=%+v", err, mgr.ListLogs())
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "loopback response") }))
	defer target.Close()
	outbound := func(creds model.NodeCredentials) map[string]any {
		return map[string]any{"type": "shadowsocks", "method": inbound.SS2022Method, "password": creds.Password, "server": "127.0.0.1", "server_port": node.Port, "tag": "proxy"}
	}
	share := func(subs []model.Subscription) model.NodeCredentials {
		link := inbound.BuildShareURI("127.0.0.1", node.Protocol, node.Port, node.Remark, inbound.NodeShareCredentials(node, subs))
		parsed, err := url.Parse(link)
		if err != nil {
			t.Fatal(err)
		}
		password, ok := parsed.User.Password()
		if !ok || parsed.User.Username() != inbound.SS2022Method {
			t.Fatal("invalid node share URI")
		}
		return model.NodeCredentials{Password: password}
	}
	testProxyClient(t, bin, outbound(share(nil)), target.URL)
	item := model.Subscription{ID: "ss-sub", Name: "SS subscription", Token: inbound.RandomHex(16), Enabled: true, NodeIds: []string{node.ID}}
	if err := st.SaveSubscription(item); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Reload(); err != nil {
		t.Fatalf("multi-user reload: %v, logs=%+v", err, mgr.ListLogs())
	}
	testProxyClient(t, bin, outbound(share([]model.Subscription{item})), target.URL)
	profile := sub.Render(item, []model.ProxyNode{node}, model.HostStatus{PublicIPv4: "127.0.0.1"}, model.PanelSettings{}, "singbox", "ipv4")
	var config struct{ Outbounds []map[string]any }
	if err := json.Unmarshal(profile.Body, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Outbounds) != 3 {
		t.Fatal("subscription did not render an SS outbound")
	}
	proxy := config.Outbounds[0]
	if proxy["password"] == share([]model.Subscription{item}).Password {
		t.Fatal("subscription reused standalone user credentials")
	}
	proxy["tag"] = "proxy"
	testProxyClient(t, bin, proxy, target.URL)
}

func testProxyClient(t *testing.T, bin string, proxy map[string]any, target string) {
	t.Helper()
	port := loopbackPort(t)
	doc := map[string]any{
		"log":       map[string]any{"level": "error"},
		"inbounds":  []map[string]any{{"type": "http", "listen": "127.0.0.1", "listen_port": port}},
		"outbounds": []map[string]any{proxy},
		"route":     map[string]any{"final": "proxy"},
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "client.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-c", path)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for deadline := time.Now().Add(4 * time.Second); ; {
		conn, err := net.DialTimeout("tcp4", addr, 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		select {
		case <-done:
			t.Fatalf("test client exited: %s", logs.String())
		default:
			if time.Now().After(deadline) {
				t.Fatal("test client failed to listen")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	transport := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: addr})}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 4 * time.Second}
	response, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil || response.StatusCode != http.StatusOK || string(data) != "loopback response" {
		t.Fatalf("unexpected proxy response HTTP %d %q: %v", response.StatusCode, data, err)
	}
}
