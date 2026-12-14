package certs

import (
	"crypto/tls"
	"os"
	"testing"
)

func TestIssueAndRenewCertificates(t *testing.T) {
	mgr := NewManager(t.TempDir())

	c, err := mgr.Issue(IssueParams{
		Domain:  "*.openmili.net",
		Method:  "self-signed",
		CA:      "Self-Signed",
		KeyType: "EC-256",
	})
	if err != nil {
		t.Fatalf("Issue wildcard EC-256: %v", err)
	}
	if _, err := os.Stat(c.CertPath); err != nil {
		t.Fatalf("cert missing on disk: %v", err)
	}
	if _, err := tls.LoadX509KeyPair(c.CertPath, c.KeyPath); err != nil {
		t.Fatalf("LoadX509KeyPair: %v", err)
	}
	if c.AutoRenew || c.DaysRemaining < 365 {
		t.Fatalf("unexpected cert metadata: %+v", c)
	}

	renewed, err := mgr.Renew(c)
	if err != nil || renewed.Status != "valid" || renewed.CertPath == c.CertPath || renewed.ID != c.ID {
		t.Fatalf("Renew failed: %v status=%s", err, renewed.Status)
	}
}
