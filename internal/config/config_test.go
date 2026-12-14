package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDevelopmentAuthenticationRequiresLoopback(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DevNoAuth = true
	if err := cfg.ValidateListeners(); err == nil {
		t.Fatal("development mode accepted the default wildcard address")
	}
	cfg.Listen, cfg.TLSListen = "127.0.0.1:8080", "[::1]:8443"
	if err := cfg.ValidateListeners(); err != nil {
		t.Fatalf("development mode rejected loopback listeners: %v", err)
	}
	cfg.TLSListen = "[::]:8443"
	if err := cfg.ValidateListeners(); err == nil {
		t.Fatal("development mode accepted a wildcard TLS listener")
	}
}

func TestLoadTrustedProxyCIDRs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("trusted_proxies: [\"127.0.0.1/32\", \"::1/128\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	restoreEnv, present := os.LookupEnv("OPENMILI_TRUSTED_PROXIES")
	t.Cleanup(func() {
		if present {
			_ = os.Setenv("OPENMILI_TRUSTED_PROXIES", restoreEnv)
		} else {
			_ = os.Unsetenv("OPENMILI_TRUSTED_PROXIES")
		}
	})
	if err := os.Unsetenv("OPENMILI_TRUSTED_PROXIES"); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"--config", path})
	if err != nil || len(cfg.TrustedProxies) != 2 {
		t.Fatalf("load proxy CIDRs from YAML: %v, %v", cfg.TrustedProxies, err)
	}
	if err := os.Setenv("OPENMILI_TRUSTED_PROXIES", "10.0.0.7/32"); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load([]string{"--config", path})
	if err != nil || len(cfg.TrustedProxies) != 1 || cfg.TrustedProxies[0].String() != "10.0.0.7/32" {
		t.Fatalf("load proxy CIDRs from environment: %v, %v", cfg.TrustedProxies, err)
	}
}

func TestContainerTLSDoesNotReplaceDatabasePort(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENMILI_LISTEN", "")
	t.Setenv("OPENMILI_TLS_LISTEN", "")
	t.Setenv("OPENMILI_CONFIG", "")
	t.Setenv("MILI_CONTAINER", "1")
	if err := os.WriteFile(filepath.Join(dir, ContainerTLSFile), []byte("tls_listen: ':15443'\nlisten: ':7777'\ndev_no_auth: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"--data-dir", dir})
	if err != nil || cfg.TLSListen != ":15443" || cfg.ListenExplicit || cfg.DevNoAuth {
		t.Fatal("incorrect container listener or config isolation", err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("tls_listen: ':9443'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load([]string{"--config", path, "--data-dir", dir})
	if err != nil || cfg.TLSListen != ":9443" || cfg.ListenExplicit {
		t.Fatal("TLS-only YAML must not override random HTTP port", err)
	}
}
