package sub

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
)

func TestSubscriptionAdaptiveRenderFormats(t *testing.T) {
	nextReset := "2026-12-30"
	sub := model.Subscription{
		ID:               "sub-1",
		Name:             "AlphaPack",
		Token:            "sub_live_abcdef1234567890",
		Enabled:          true,
		NodeIds:          []string{"n1"},
		UsedUpGB:         2,
		UsedDownGB:       5,
		QuotaPerCycleGB:  100,
		IncludeIPv6Nodes: true,
		CyclePolicy: model.CycleResetPolicy{
			Enabled:     true,
			NextResetAt: &nextReset,
		},
	}
	nodes := []model.ProxyNode{
		{
			ID:       "n1",
			Tag:      "vless-443",
			Remark:   "SG-Node",
			Protocol: "vless-reality",
			IPStack:  "dual",
			Port:     443,
			Enabled:  true,
			Credentials: model.NodeCredentials{
				UUID:      "node-uuid-ignored-in-sub",
				PublicKey: "pubkey123",
				ShortID:   "abcd1234",
				SNI:       "www.microsoft.com",
			},
		},
	}
	host := model.HostStatus{
		PublicIPv4:    "45.76.192.41",
		PublicIPv6:    "2001:19f0:4400:2a81::1",
		IPv6Available: true,
	}
	settings := model.PanelSettings{BillingMode: "bidirectional", DefaultShareAddress: "ipv4"}

	expectedDerivedUUID := inbound.DeriveSubUUID(sub.Token, "n1")

	resB64 := Render(sub, nodes, host, settings, "base64", "auto")
	decodedBytes, err := base64.StdEncoding.DecodeString(string(resB64.Body))
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(decodedBytes)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines (IPv4 + IPv6 replica), got %d: %v", len(lines), lines)
	}
	if !strings.Contains(lines[0], expectedDerivedUUID) {
		t.Fatalf("expected derived sub UUID %s in URI %s", expectedDerivedUUID, lines[0])
	}
	if !strings.Contains(lines[1], "[2001:19f0:4400:2a81::1]:443") {
		t.Fatalf("expected RFC 3986 bracketed IPv6 in URI %s", lines[1])
	}

	if !strings.Contains(resB64.UserinfoHeader, "download=10737418240;") {
		t.Fatalf("unexpected 2x Userinfo header: %s", resB64.UserinfoHeader)
	}

	resClash := Render(sub, nodes, host, settings, DetectFormat("", "ClashMetaForAndroid/2.10"), "auto")
	if !strings.Contains(string(resClash.Body), expectedDerivedUUID) || !strings.Contains(string(resClash.Body), "proxies:") {
		t.Fatalf("unexpected clash YAML:\n%s", string(resClash.Body))
	}

	if !strings.Contains(string(resClash.Body), "name: Mili-UI Auto") || !strings.Contains(string(resClash.Body), "MATCH,Mili-UI Auto") {
		t.Fatal("Clash group and final rule must use the same Mili-UI name")
	}

	resSB := Render(sub, nodes, host, settings, DetectFormat("", "sing-box 1.11.0"), "auto")
	var sbDoc map[string]any
	if err := json.Unmarshal(resSB.Body, &sbDoc); err != nil {
		t.Fatalf("sing-box JSON invalid: %v", err)
	}

	natHost := model.HostStatus{PublicIPv4: "172.17.0.2", PublicIPv6: "", IPv6Available: false}
	overrideSettings := model.PanelSettings{
		BillingMode:         "unidirectional",
		IPv6Enabled:         true,
		DefaultShareAddress: "dual",
		CustomShareHost:     "edge.example.com",
		CustomShareHostV6:   "2001:db8::cafe",
	}
	resDual := Render(sub, nodes, natHost, overrideSettings, "base64", "auto")
	decodedDual, err := base64.StdEncoding.DecodeString(string(resDual.Body))
	if err != nil {
		t.Fatalf("dual base64 decode: %v", err)
	}
	dualLines := strings.Split(strings.TrimSpace(string(decodedDual)), "\n")
	if len(dualLines) != 2 {
		t.Fatalf("expected 2 dual-stack lines with overrides, got %d: %v", len(dualLines), dualLines)
	}
	if !strings.Contains(dualLines[0], "edge.example.com:443") || !strings.Contains(dualLines[1], "[2001:db8::cafe]:443") {
		t.Fatalf("expected custom v4 and v6 hosts, got: %v", dualLines)
	}
}
