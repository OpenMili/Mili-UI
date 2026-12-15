package store

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"

	"github.com/openmili/openmili-vpn/internal/model"
)

func TestEmptyPanelReopenPreservesExplicitData(t *testing.T) {
	dir := t.TempDir()
	for pass := 0; pass < 3; pass++ {
		st, _, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := st.ListNodes()
		if err != nil {
			t.Fatal(err)
		}
		subs, err := st.ListSubscriptions()
		if err != nil {
			t.Fatal(err)
		}
		if pass < 2 && (len(nodes) != 0 || len(subs) != 0) {
			t.Fatal("new or restarted empty panel created a node or subscription")
		}
		if pass == 1 {
			// The old default ID may have been edited by the administrator.
			if err = st.SaveNode(model.ProxyNode{ID: "node-1", Port: 443, Remark: "keep", ShareURI: "fixture"}); err != nil {
				t.Fatal(err)
			}
			if err = st.SaveSubscription(model.Subscription{ID: "sub-1", Token: "keep", NodeIds: []string{"node-1"}}); err != nil {
				t.Fatal(err)
			}
		}
		if pass == 2 && (len(nodes) != 1 || nodes[0].ShareURI != "fixture" || len(subs) != 1 || subs[0].Token != "keep") {
			t.Fatal("existing data modified during upgrade")
		}
		if err = st.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSQLiteStorePersistenceAndBackup(t *testing.T) {
	dir := t.TempDir()
	st, initPass, err := Open(dir)
	if err != nil {
		t.Fatalf("Open store: %v", err)
	}
	if initPass == "" {
		t.Fatal("expected initial random admin password on first boot")
	}

	if !st.VerifyAdminLogin("admin", initPass) {
		t.Fatal("VerifyAdminLogin failed for initial generated password")
	}

	warpCfg, err := st.GetWarp()
	if err != nil || warpCfg.Enabled {
		t.Fatalf("expected warp disabled by default, got %+v err=%v", warpCfg, err)
	}
	vg, err := st.GetVpnGate()
	if err != nil || vg.Enabled || vg.Fetched {
		t.Fatalf("expected vpngate disabled/unfetched by default, got %+v err=%v", vg, err)
	}

	newNode := model.ProxyNode{
		ID:          "node-test-hy2",
		Tag:         "hy2-18443",
		Remark:      "Test-HY2",
		Protocol:    "hysteria2",
		IPStack:     "dual",
		Listen:      "::",
		Port:        18443,
		Enabled:     true,
		OutboundTag: "direct",
	}
	if err := st.SaveNode(newNode); err != nil {
		t.Fatalf("SaveNode: %v", err)
	}

	keyMeta, rawSecret, err := st.CreateApiKey("billing-test", "read-write")
	if err != nil {
		t.Fatalf("CreateApiKey: %v", err)
	}
	if verified, ok := st.VerifyApiKey(rawSecret); !ok || verified.ID != keyMeta.ID {
		t.Fatalf("VerifyApiKey failed: ok=%v", ok)
	}

	warpCfg.Enabled = true
	warpCfg.PrivateKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
	warpCfg.Reserved = []int{3, 42, 71}
	if err := st.SaveWarp(warpCfg); err != nil {
		t.Fatal(err)
	}
	backupBytes, err := st.ExportBackupJSON()
	if err != nil {
		t.Fatalf("ExportBackupJSON: %v", err)
	}
	_ = st.Close()

	st2, secondPass, err := Open(dir)
	if err != nil {
		t.Fatalf("Reopen store: %v", err)
	}
	defer st2.Close()
	if secondPass != "" {
		t.Fatalf("expected empty password on subsequent boot, got %q", secondPass)
	}

	got, err := st2.GetNode("node-test-hy2")
	if err != nil || got.Port != 18443 {
		t.Fatalf("node failed to persist across reopen: got=%+v err=%v", got, err)
	}

	freshDir := t.TempDir()
	st3, _, err := Open(freshDir)
	if err != nil {
		t.Fatalf("Open fresh store: %v", err)
	}
	defer st3.Close()
	if err := st3.ImportBackupJSON(backupBytes); err != nil {
		t.Fatalf("ImportBackupJSON: %v", err)
	}
	restoredWarp, err := st3.GetWarp()
	if err != nil || restoredWarp.PrivateKey != warpCfg.PrivateKey || !slices.Equal(restoredWarp.Reserved, warpCfg.Reserved) {
		t.Fatalf("restored WARP credentials did not match the backup: %v", err)
	}
	var legacy map[string]json.RawMessage
	if err := json.Unmarshal(backupBytes, &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "migration")
	legacy["warp"], err = json.Marshal(warpCfg) // The old export used the public JSON form.
	if err != nil {
		t.Fatal(err)
	}
	legacyBytes, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := st3.ImportBackupJSON(legacyBytes); err != nil {
		t.Fatalf("restore legacy backup on existing installation: %v", err)
	}
	restoredWarp, err = st3.GetWarp()
	if err != nil || restoredWarp.PrivateKey != warpCfg.PrivateKey || !slices.Equal(restoredWarp.Reserved, warpCfg.Reserved) {
		t.Fatalf("legacy backup overwrote existing WARP credentials: %v", err)
	}
	restored, err := st3.GetNode("node-test-hy2")
	if err != nil || restored.Remark != "Test-HY2" {
		t.Fatalf("restored node mismatch: %+v err=%v", restored, err)
	}
}
