package core

import (
	"context"
	"fmt"
	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestRealSharedInboundUsage(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	port := loopbackPort(t)
	n := model.ProxyNode{ID: "line-1", Tag: "shared-1", Protocol: "http", Enabled: true, IPStack: "v4", Listen: "127.0.0.1", Port: port}
	if err := st.SaveNode(n); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"alpha", "beta"} {
		if err := st.SaveSubscription(model.Subscription{ID: id, Name: id, Token: "token-" + id, Enabled: true, NodeIds: []string{n.ID}}); err != nil {
			t.Fatal(err)
		}
	}
	release := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte(strings.Repeat("x", 65536)))
		w.(http.Flusher).Flush()
		<-release
	}))
	defer target.Close()
	defer close(release)
	mgr := NewManager(st, bin, loopbackPort(t))
	defer mgr.Stop()
	if err := mgr.Reload(); err != nil {
		t.Fatalf("reload: %v %v", err, mgr.ListLogs())
	}
	ctx, cancel := context.WithCancel(context.Background())
	end := make(chan struct{})
	go func() { defer close(end); mgr.telemetryLoop(ctx) }()
	defer func() { cancel(); <-end }()
	proxy := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port), User: url.UserPassword(inbound.SubscriptionLogin("http", "alpha"), inbound.DeriveSubPassword("token-alpha", n.ID, port))}
	client := http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy)}, Timeout: 12 * time.Second}
	resp, e := client.Get(target.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("test request HTTP %d", resp.StatusCode)
	}
	deadline := time.Now().Add(7 * time.Second)
	for time.Now().Before(deadline) {
		a, _ := st.GetSubscription("alpha")
		b, _ := st.GetSubscription("beta")
		line, _ := st.GetNode(n.ID)
		if b.UsedDownGB != 0 {
			t.Fatal("idle subscriber charged")
		}
		if a.UsedDownGB > 0 && line.UsedDownGB > 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("missing traffic for a real connection: %+v", mgr.ListConnections())
}
func TestIdentityAndRuleAmbiguity(t *testing.T) {
	u, tag, sig := identity("inbound=http-1 auth_user=sub:alice port=443 => route(shared)")
	if u != "alice" || tag != "http-1" || sig != "port=443" {
		t.Fatal(u, tag, sig)
	}
	u, _, _ = identity("auth_user=[sub:alice sub:bob] => route(shared)")
	if u != "" {
		t.Fatal("ambiguous user")
	}
	if counterDelta(6, 8) != 6 {
		t.Fatal("reset")
	}
}
