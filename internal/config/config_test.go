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
