package certs

import (
	"github.com/openmili/openmili-vpn/internal/model"
	"os"
	"testing"
	"time"
)

func TestNoFallbackOrFalseTrust(t *testing.T) {
	m := NewManager(t.TempDir())
	t.Setenv("OPENMILI_CF_DNS_TOKEN", "")
	for _, p := range []IssueParams{{Domain: "example.invalid", Method: "manual"}, {Domain: "example.invalid", Method: "acme-dns", DnsProvider: "cloudflare"}, {Domain: "example.invalid", Method: "acme-http", CA: "ZeroSSL"}, {Domain: "localhost", Method: "acme-http"}, {Domain: "example.invalid", Method: "unknown"}} {
		if _, e := m.Issue(p); e == nil {
			t.Fatal("should fail", p.Method)
		}
	}
	cert, e := m.Issue(IssueParams{Domain: "example.invalid", Method: "self-signed"})
	if e != nil {
		t.Fatal(e)
	}
	cert.Method = "acme-http"
	cert.CA = "Let's Encrypt"
	Inspect(&cert, time.Now())
	if !cert.Untrusted || cert.Status != "error" {
		t.Fatal("legacy fake ACME not detected")
	}
	pem, _ := os.ReadFile(cert.CertPath)
	key, _ := os.ReadFile(cert.KeyPath)
	if _, err := m.savePair(IssueParams{Domain: cert.Domain}, pem, key, true); err == nil {
		t.Fatal("self-signed chain accepted as public")
	}
	if _, err := m.Issue(IssueParams{Domain: "other.invalid", Method: "manual", ManualCert: string(pem), ManualKey: string(key)}); err == nil {
		t.Fatal("wrong hostname")
	}
	var broken model.ManagedCertificate
	broken.Method = "acme-http"
	Inspect(&broken, time.Now())
	if !broken.Untrusted {
		t.Fatal("missing certificate not flagged")
	}
}
