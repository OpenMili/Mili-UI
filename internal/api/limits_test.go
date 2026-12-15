package api

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionDeliveryAndRenewal(t *testing.T) {
	st, h := testHandlerWithNode(t)
	due := "2001-01-01"
	nodes, _ := st.ListNodes()
	cfg, _ := st.GetSettings()
	now := cfg.LocalTime(time.Now())
	for _, id := range []string{"normal", "over", "past", "last", "manual"} {
		s := model.Subscription{ID: id, Name: "<script>name</script>", Token: "key-" + id, NodeIds: []string{nodes[0].ID}, Enabled: id != "manual", QuotaPerCycleGB: 10, ExpiresAt: now.AddDate(0, 1, 0).Format(time.DateOnly)}
		switch id {
		case "over":
			s.UsedDownGB = 12
		case "past", "manual":
			s.ExpiresAt = due
		case "last":
			s.CyclePolicy = model.CycleResetPolicy{Enabled: true, IntervalDays: 30, NextResetAt: &due, CurrentCycle: 1, MaxCycles: 1}
		}
		if err := st.SaveSubscription(s); err != nil {
			t.Fatal(err)
		}
		want := 404
		if id == "normal" {
			want = 200
		}
		response := requestConfig(t, h, "GET", "/sub/key-"+id+"?target=singbox", nil, want)
		if response.Header().Get("Cache-Control") == "" {
			t.Fatal("cacheable subscription")
		}
	}
	req := httptest.NewRequest("GET", "/sub/key-normal", nil)
	req.Header.Set("Accept", "text/html")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "复制订阅") || strings.Contains(w.Body.String(), "<script>name") || strings.Contains(w.Body.String(), "key-normal") {
		t.Fatal("unsafe or missing page")
	}
	req = httptest.NewRequest("GET", "/sub/key-normal?target=singbox", nil)
	req.Header.Set("Accept", "text/html")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if !json.Valid(w.Body.Bytes()) {
		t.Fatal("explicit format ignored")
	}
	m := core.NewManager(st, "no-core-here", 0)
	data, e := m.CompileCurrent()
	if e != nil {
		t.Fatal(e)
	}
	var config struct {
		Inbounds []struct{ Users []struct{ Name string } }
	}
	if json.Unmarshal(data, &config) != nil || len(config.Inbounds) != 1 || len(config.Inbounds[0].Users) != 2 || config.Inbounds[0].Users[1].Name != "sub:normal" {
		t.Fatal("unexpected compiled subscribers")
	}
	path := "/api/v1/subscriptions/batch"
	requestConfig(t, h, "POST", path, map[string]any{"ids": []string{"normal", "normal"}, "group": "broken"}, 400)
	requestConfig(t, h, "POST", path, map[string]any{"ids": []string{"normal", "missing"}, "group": "broken"}, 404)
	n, _ := st.GetSubscription("normal")
	if n.Group != "" {
		t.Fatal("partial write")
	}
	requestConfig(t, h, "POST", path, map[string]any{"ids": []string{"past", "last", "manual"}, "extendDays": 30, "group": "team"}, 200)
	for _, id := range []string{"past", "last", "manual"} {
		item, _ := st.GetSubscription(id)
		if item.Enabled == (id == "manual") || item.Group != "team" || item.ExpiresAt != now.AddDate(0, 0, 29).Format(time.DateOnly) {
			t.Fatalf("bad renewal: %+v", item)
		}
	}
	requestConfig(t, h, "POST", path, map[string]any{"ids": []string{"over"}, "resetUsage": true}, 200)
	requestConfig(t, h, "GET", "/sub/key-over", nil, 200)
}
func TestCertificateFailurePreservesLivePair(t *testing.T) {
	st, _, e := store.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	mgr := certs.NewManager(st.DataDir())
	item, e := mgr.Issue(certs.IssueParams{Domain: "sample.invalid", Method: "self-signed"})
	if e != nil {
		t.Fatal(e)
	}
	original, _ := os.ReadFile(item.CertPath)
	item.Method = "acme-dns"
	item.CA = "Let's Encrypt"
	item.DnsProvider = "cloudflare"
	t.Setenv("OPENMILI_CF_DNS_TOKEN", "")
	if e := st.SaveCertificate(item); e != nil {
		t.Fatal(e)
	}
	s := Server{store: st, certMgr: mgr}
	if _, e := s.renewCertificate(context.Background(), item); e == nil {
		t.Fatal("DNS succeeded without token")
	}
	got, _ := st.GetCertificate(item.ID)
	actual, _ := os.ReadFile(got.CertPath)
	if got.RenewalError == "" || got.CertPath != item.CertPath || !bytes.Equal(original, actual) {
		t.Fatal("active certificate changed")
	}
}
func TestGroupImportAtomic(t *testing.T) {
	st, h := testConfigHandler(t)
	list := []model.OutboundItem{{Name: "a", Tag: "a", Kind: "http", Server: "127.0.0.1:11975"}, {Name: "b", Tag: "a", Kind: "http", Server: "127.0.0.1:11976"}}
	before, _ := st.ListOutbounds()
	req := httptest.NewRequest("POST", "/api/v1/outbounds/import", bytes.NewReader(mustJSON(t, list)))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code < 400 {
		t.Fatal("duplicate group member accepted")
	}
	after, _ := st.ListOutbounds()
	if len(after) != len(before) {
		t.Fatal("partial import")
	}
	list[1].Tag = "b"
	requestConfig(t, h, "POST", "/api/v1/outbounds/import", list, 201)
	g := model.OutboundItem{Tag: "pool", Kind: "urltest", Members: []string{"a", "b"}, Name: "pool"}
	requestConfig(t, h, "POST", "/api/v1/outbounds/custom", g, 201)
	g.Tag = "bad"
	g.Members = []string{"direct", "a"}
	requestConfig(t, h, "POST", "/api/v1/outbounds/custom", g, 400)
	requestConfig(t, h, "POST", "/api/v1/outbounds/probe", nil, 503)
	requestConfig(t, h, "POST", "/api/v1/rulesets/update-all", nil, 502)
	requestConfig(t, h, "POST", "/api/v1/outbounds/preview", map[string]string{"url": "https://127.0.0.1/local"}, 400)
}
func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
