package core

import (
	"context"
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRuleValidationAndGroup(t *testing.T) {
	bin := testSingBox(t)
	st := runtimeStore(t)
	m := NewManager(st, bin, loopbackPort(t))
	path := filepath.Join(st.DataDir(), "test.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"rules":[{"domain_suffix":["example.test"]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	rs := model.RuleSetItem{LocalPath: path, Format: "source"}
	for host, want := range map[string]bool{"a.example.test": true, "badexample.test": false} {
		if hit, known := m.MatchSet(context.Background(), rs, host); !known || hit != want {
			t.Fatal(host, hit, known)
		}
	}
	for _, ob := range []model.OutboundItem{{ID: "a", Tag: "left", Kind: "http", Server: "127.0.0.1:13800", Source: "custom"}, {ID: "b", Tag: "right", Kind: "socks5", Server: "127.0.0.1:13801", Source: "custom"}, {ID: "g", Tag: "fastest", Kind: "urltest", Source: "custom", Members: []string{"left", "right"}}} {
		if err := st.SaveOutbound(ob); err != nil {
			t.Fatal(err)
		}
	}
	if ok, e := m.CheckCurrent(); !ok || e != nil {
		t.Fatal(e)
	}
	if err := st.DeleteOutbound("a"); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteOutbound("b"); err != nil {
		t.Fatal(err)
	}
	tags, _ := m.AvailableOutboundTags()
	if tags["fastest"] {
		t.Fatal("empty group usable")
	}
}
func TestMonthlyProtectionOnlyPausesRuntime(t *testing.T) {
	st := runtimeStore(t)
	s, _ := st.GetSettings()
	s.MonthlyQuotaGB = 100
	s.AutoSuspendOnQuota = true
	s.BillingMode = "unidirectional"
	if e := st.SaveSettings(s); e != nil {
		t.Fatal(e)
	}
	if e := st.SaveNode(model.ProxyNode{Enabled: true, ID: "local", Tag: "local", Port: 32015, Protocol: "http"}); e != nil {
		t.Fatal(e)
	}
	if e := st.RecordTraffic(nil, nil, nil, store.UsageBucket{Minute: time.Now().Unix() / 60, Down: 98 << 30}); e != nil {
		t.Fatal(e)
	}
	m := NewManager(st, "no-runtime", 0)
	count := func() int {
		raw, e := m.CompileCurrent()
		if e != nil {
			t.Fatal(e)
		}
		var doc struct{ Inbounds []json.RawMessage }
		if e = json.Unmarshal(raw, &doc); e != nil {
			t.Fatal(e)
		}
		return len(doc.Inbounds)
	}
	if count() != 0 {
		t.Fatal("monthly quota not enforced")
	}
	n, _ := st.GetNode("local")
	if !n.Enabled {
		t.Fatal("operator settings changed")
	}
	s.AutoSuspendOnQuota = false
	if e := st.SaveSettings(s); e != nil {
		t.Fatal(e)
	}
	if count() != 1 {
		t.Fatal("resume did not work")
	}
}
