package core

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"net"
	"strconv"
	"testing"
	"time"
)

func TestRuntimeProtectionAndResume(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	port := loopbackPort(t)
	n := model.ProxyNode{ID: "only", Tag: "test", Port: port, Enabled: true, Protocol: "http", IPStack: "v4", Listen: "127.0.0.1"}
	if e := st.SaveNode(n); e != nil {
		t.Fatal(e)
	}
	cfg, _ := st.GetSettings()
	cfg.BillingMode = "unidirectional"
	cfg.MonthlyQuotaGB = 100
	cfg.AutoSuspendOnQuota = true
	if e := st.SaveSettings(cfg); e != nil {
		t.Fatal(e)
	}
	m := NewManager(st, bin, loopbackPort(t))
	defer m.Stop()
	check := func(want bool) {
		t.Helper()
		if e := m.Reload(); e != nil {
			t.Fatalf("reload %v: %s %+v", want, e, m.ListLogs())
		}
		if !m.CollectHostStatus().CoreRunning {
			t.Fatal("core management unavailable")
		}
		conn, err := net.DialTimeout("tcp4", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
		if conn != nil {
			_ = conn.Close()
		}
		if (err == nil) != want {
			t.Fatalf("inbound reachable=%t; want %t", err == nil, want)
		}
	}
	check(true)
	if e := st.RecordTraffic(nil, nil, nil, store.UsageBucket{Minute: time.Now().Unix() / 60, Down: 98 << 30}); e != nil {
		t.Fatal(e)
	}
	check(false)
	cfg.MonthlyQuotaGB = 200
	if e := st.SaveSettings(cfg); e != nil {
		t.Fatal(e)
	}
	check(true)
}
