package store

import (
	"crypto/tls"
	"encoding/json"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/openmili/openmili-vpn/internal/certs"
	"github.com/openmili/openmili-vpn/internal/model"
)

func TestMigrationBackupRestoresCertificatesVPNGateAndCredentials(t *testing.T) {
	source, password, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	sourceCert, err := certs.NewManager(source.DataDir()).Issue(certs.IssueParams{Domain: "migration.example.test", Method: "self-signed", KeyType: "EC-256"})
	if err != nil {
		t.Fatal(err)
	}
	if err := source.SaveCertificate(sourceCert); err != nil {
		t.Fatal(err)
	}
	certPath, _, err := source.DefaultTLSPaths()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := source.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.PanelCertID = &sourceCert.ID
	if err := source.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	port := 19102
	vpn := model.VpnGatePoolConfig{Enabled: true, Fetched: true, IsolationMode: "linux-netns", Nodes: []model.VpnGateNode{{
		ID: "migration-vpn", Active: true, Port: 1194, BridgePort: &port, OvpnConfig: "client\nproto udp\n",
	}}}
	if err := source.SaveVpnGate(vpn); err != nil {
		t.Fatal(err)
	}
	key, rawKey, err := source.CreateApiKey("migration-key", "read")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := source.ExportBackupJSON()
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := target.ImportBackupJSON(backup); err != nil {
		t.Fatal(err)
	}
	cert, err := target.GetCertificate(sourceCert.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cert.CertPath == sourceCert.CertPath || cert.KeyPath == sourceCert.KeyPath || filepath.Dir(cert.CertPath) == filepath.Dir(sourceCert.CertPath) {
		t.Fatal("restore reused source file paths")
	}
	if _, err := tls.LoadX509KeyPair(cert.CertPath, cert.KeyPath); err != nil {
		t.Fatal(err)
	}
	targetCert, targetKey, err := target.DefaultTLSPaths()
	if err != nil || targetCert == certPath {
		t.Fatalf("default TLS paths did not migrate: %v", err)
	}
	if _, err := tls.LoadX509KeyPair(targetCert, targetKey); err != nil {
		t.Fatal(err)
	}
	restoredVPN, err := target.GetVpnGate()
	vpn.Nodes[0].BridgePort = nil
	if err != nil || !reflect.DeepEqual(restoredVPN, vpn) {
		t.Fatalf("VPNGate config did not round trip: %v", err)
	}
	if got, ok := target.VerifyApiKey(rawKey); !ok || got.ID != key.ID {
		t.Fatal("API key did not migrate")
	}
	if !target.VerifyAdminLogin("admin", password) {
		t.Fatal("administrator credentials did not migrate")
	}

	var broken BackupPayload
	if err := json.Unmarshal(backup, &broken); err != nil {
		t.Fatal(err)
	}
	broken.Settings.AdminUsername = "should-not-commit"
	broken.Migration.Certificates[0].Pair.Key = "invalid certificate key"
	raw, err := json.Marshal(broken)
	if err != nil {
		t.Fatal(err)
	}
	if err := target.ImportBackupJSON(raw); err == nil {
		t.Fatal("invalid key was accepted")
	}
	previous, err := target.GetCertificate(sourceCert.ID)
	if err != nil || previous.CertPath != cert.CertPath || !target.VerifyAdminLogin("admin", password) {
		t.Fatalf("rejected backup changed the active installation: %v", err)
	}
}

func TestUsageIncrementsSurviveConcurrentConfigurationSave(t *testing.T) {
	st, _, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	node := model.ProxyNode{ID: "usage-node", Remark: "Original"}
	if err := st.SaveNode(node); err != nil {
		t.Fatal(err)
	}
	stale, err := st.GetNode(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	stale.Remark = "Edited"
	const writes = 16
	var workers sync.WaitGroup
	errors := make(chan error, writes+1)
	for range writes {
		workers.Go(func() { errors <- st.ApplyTraffic(map[string][2]int64{node.ID: {1 << 29, 1 << 30}}, nil, nil) })
	}
	workers.Go(func() { errors <- st.SaveNode(stale) })
	workers.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.GetNode(node.ID)
	if err != nil || got.Remark != stale.Remark || got.UsedUpGB != writes/2 || got.UsedDownGB != writes {
		t.Fatalf("concurrent updates did not preserve configuration and counters: %+v, %v", got, err)
	}
}
