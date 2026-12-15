package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestConfigureAdminKeepsPasswordCharacters(t *testing.T) {
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const password = "  fixture:pass$2026  "
	var output bytes.Buffer
	if err := configureAdminFromReader(st, "custom-admin", strings.NewReader(password+"\n"), &output); err != nil {
		t.Fatal(err)
	}
	if !st.VerifyAdminLogin("custom-admin", password) || !strings.Contains(output.String(), "PASSWORD="+password+"\n") {
		t.Fatal("administrator credentials changed during setup")
	}
	if err := verifyAdminFromReader(st, strings.NewReader(password+"\n")); err != nil {
		t.Fatal(err)
	}
}

func TestPortCheckDetectsAnExistingListener(t *testing.T) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := checkTCPPort(listener.Addr().(*net.TCPAddr).Port); err == nil {
		t.Fatal("reported an occupied port as available")
	}
}

func TestWritingHTTPSListenerPreservesExistingSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("listen: ':8081'\nsingbox_bin: '/opt/custom/sing-box'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeTLSListen(path, ":8443"); err != nil {
		t.Fatal(err)
	}
	if err := writeTLSListen(path, ":9443"); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load([]string{"--config", path})
	if err != nil || cfg.TLSListen != ":9443" || cfg.Listen != ":8081" || cfg.SingBoxBin != "/opt/custom/sing-box" {
		t.Fatalf("HTTPS configuration lost settings: %+v, %v", cfg, err)
	}
}

func TestGeneratedAdminPasswords(t *testing.T) {
	st, initial, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var output bytes.Buffer
	if err := configureAdminFromReader(st, "mili_test", strings.NewReader("\n"), &output); err != nil {
		t.Fatal(err)
	}
	_, password, ok := strings.Cut(strings.TrimSpace(output.String()), "PASSWORD=")
	if !ok || len(initial) != 14 || len(password) != 14 || initial == password || !st.VerifyAdminLogin("mili_test", password) {
		t.Fatal("invalid generated credentials")
	}
	fresh, err := st.ResetAdminCredentials()
	if err != nil || len(fresh) != 14 || fresh == password || !st.VerifyAdminLogin("mili_test", fresh) {
		t.Fatal("invalid reset credentials")
	}
}
