package certs

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/inbound"
	"github.com/openmili/openmili-vpn/internal/model"
)

type IssueParams struct {
	Domain      string `json:"domain"`
	Method      string `json:"method"`
	DnsProvider string `json:"dnsProvider,omitempty"`
	DnsApiToken string `json:"dnsApiToken,omitempty"`
	CA          string `json:"ca"`
	KeyType     string `json:"keyType"`
	ManualCert  string `json:"manualCert,omitempty"`
	ManualKey   string `json:"manualKey,omitempty"`
}

type Manager struct {
	certsDir string
	mu       sync.Mutex
}

func NewManager(dataDir string) *Manager {
	dir := filepath.Join(dataDir, "certs")
	_ = os.MkdirAll(dir, 0o755)
	return &Manager{certsDir: dir}
}

func EnsureDefaultSelfSigned(dataDir string) (string, string, error) {
	dir := filepath.Join(dataDir, "certs", "_auto")
	certPath, keyPath := filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")
	if _, err1 := os.Stat(certPath); err1 == nil {
		if _, err2 := os.Stat(keyPath); err2 == nil {
			return certPath, keyPath, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	certPEM, keyPEM, _, err := generateSelfSignedPEM("openmili.local", "EC-256", 3650)
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}

func (m *Manager) Issue(p IssueParams) (model.ManagedCertificate, error) {
	return m.IssueContext(context.Background(), p, "")
}
func (m *Manager) IssueContext(ctx context.Context, p IssueParams, webroot string) (model.ManagedCertificate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var zero model.ManagedCertificate
	p.Domain = strings.TrimSpace(p.Domain)
	if p.Domain == "" {
		return zero, errors.New("domain is required")
	}
	if p.KeyType == "" {
		p.KeyType = "EC-256"
	}
	if p.KeyType != "EC-256" && p.KeyType != "RSA-2048" {
		return zero, errors.New("invalid key type")
	}
	if p.Method == "acme-http" || p.Method == "acme-dns" {
		if p.CA != "" && p.CA != "Let's Encrypt" {
			return zero, errors.New("unsupported CA")
		}
		ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
		defer cancel()
		return m.issueACME(ctx, p, webroot)
	}
	var certPEM, keyPEM []byte
	var err error
	switch p.Method {
	case "manual":
		p.CA = "Custom"
		certPEM, keyPEM = []byte(p.ManualCert), []byte(p.ManualKey)
	case "self-signed":
		p.CA = "Self-Signed"
		certPEM, keyPEM, _, err = generateSelfSignedPEM(p.Domain, p.KeyType, 3650)
		if err != nil {
			return zero, err
		}
	default:
		return zero, errors.New("select a certificate method")
	}
	return m.savePair(p, certPEM, keyPEM, false)
}
func (m *Manager) savePair(p IssueParams, certPEM, keyPEM []byte, public bool) (model.ManagedCertificate, error) {
	var zero model.ManagedCertificate
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return zero, fmt.Errorf("invalid PEM keypair: %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return zero, err
	}
	host := strings.Replace(p.Domain, "*.", "verify.", 1)
	if err := leaf.VerifyHostname(host); err != nil {
		return zero, err
	}
	if time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return zero, errors.New("certificate is outside its validity period")
	}
	if public {
		pool := x509.NewCertPool()
		for _, der := range pair.Certificate[1:] {
			c, e := x509.ParseCertificate(der)
			if e != nil {
				return zero, e
			}
			pool.AddCert(c)
		}
		if _, e := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool}); e != nil {
			return zero, fmt.Errorf("invalid public certificate chain: %w", e)
		}
	}
	dir, e := os.MkdirTemp(m.certsDir, "pair-")
	if e != nil {
		return zero, e
	}
	cp, kp := filepath.Join(dir, "fullchain.pem"), filepath.Join(dir, "privkey.pem")
	if e = os.WriteFile(cp, certPEM, 0600); e == nil {
		e = os.WriteFile(kp, keyPEM, 0600)
	}
	if e != nil {
		_ = os.Remove(cp)
		_ = os.Remove(kp)
		_ = os.Remove(dir)
		return zero, e
	}
	record := model.ManagedCertificate{ID: "cert-" + inbound.RandomHex(8), Domain: p.Domain, Method: p.Method, CA: p.CA, DnsProvider: p.DnsProvider, KeyType: p.KeyType, CertPath: cp, KeyPath: kp, ExpiresAt: leaf.NotAfter.UTC().Format(time.DateOnly), AutoRenew: public, UsedBy: []string{}}
	Refresh(&record, time.Now())
	return record, nil
}
func Refresh(c *model.ManagedCertificate, now time.Time) {
	d, e := time.Parse(time.DateOnly, c.ExpiresAt)
	if e != nil {
		c.Status = "error"
		return
	}
	c.DaysRemaining = max(0, int(d.Sub(now.UTC().Truncate(24*time.Hour)).Hours()/24))
	c.Status = "valid"
	if c.DaysRemaining <= 20 {
		c.Status = "expiring"
	}
	if c.DaysRemaining == 0 && now.After(d.AddDate(0, 0, 1)) {
		c.Status = "error"
	}
}

// Detect old web-issued pairs that were stored as ACME even though they were self-signed.
func Inspect(c *model.ManagedCertificate, now time.Time) {
	Refresh(c, now)
	if c.Method != "acme-http" && c.Method != "acme-dns" {
		return
	}
	pair, e := tls.LoadX509KeyPair(c.CertPath, c.KeyPath)
	if e != nil || len(pair.Certificate) == 0 {
		c.Status = "error"
		c.Untrusted = true
		return
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		c.Status = "error"
		c.Untrusted = true
		return
	}
	c.ExpiresAt = leaf.NotAfter.UTC().Format(time.DateOnly)
	Refresh(c, now)
	c.Untrusted = leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) == nil || leaf.VerifyHostname(strings.Replace(c.Domain, "*.", "verify.", 1)) != nil
	if c.Untrusted || !now.Before(leaf.NotAfter) || now.Before(leaf.NotBefore) {
		c.Status = "error"
	}
}
func (m *Manager) Renew(c model.ManagedCertificate) (model.ManagedCertificate, error) {
	return m.RenewContext(context.Background(), c, "")
}
func (m *Manager) RenewContext(ctx context.Context, c model.ManagedCertificate, webroot string) (model.ManagedCertificate, error) {
	if c.Method == "manual" {
		return c, errors.New("manual certificates must be re-uploaded")
	}
	p := IssueParams{Domain: c.Domain, Method: c.Method, KeyType: c.KeyType, CA: c.CA, DnsProvider: c.DnsProvider}
	if p.CA == "Self-Signed (ACME fallback)" {
		p.CA = "Let's Encrypt"
	}
	next, err := m.IssueContext(ctx, p, webroot)
	if err != nil {
		return c, err
	}
	next.ID, next.UsedBy, next.AutoRenew = c.ID, c.UsedBy, c.AutoRenew
	return next, nil
}

func generateSelfSignedPEM(domain, keyType string, validDays int) (certPEM, keyPEM []byte, expiresAt time.Time, err error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	now := time.Now().UTC()
	expiresAt = now.Add(time.Duration(validDays) * 24 * time.Hour)

	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   domain,
			Organization: []string{"Mili-sing-box-ui"},
		},
		DNSNames:              []string{domain},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              expiresAt,
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	var priv any
	var pub any
	var keyBlock *pem.Block

	if keyType == "RSA-2048" {
		k, genErr := rsa.GenerateKey(rand.Reader, 2048)
		if genErr != nil {
			return nil, nil, time.Time{}, genErr
		}
		priv = k
		pub = &k.PublicKey
		keyBlock = &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}
	} else {
		k, genErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if genErr != nil {
			return nil, nil, time.Time{}, genErr
		}
		der, mErr := x509.MarshalECPrivateKey(k)
		if mErr != nil {
			return nil, nil, time.Time{}, mErr
		}
		priv = k
		pub = &k.PublicKey
		keyBlock = &pem.Block{Type: "EC PRIVATE KEY", Bytes: der}
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, pub, priv)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM = pem.EncodeToMemory(keyBlock)
	return certPEM, keyPEM, expiresAt, nil
}

func parseCertExpiry(certPEM []byte) (time.Time, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return time.Time{}, errors.New("no PEM certificate block")
	}
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return c.NotAfter, nil
}
