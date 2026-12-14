package certs

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
	"golang.org/x/crypto/acme"
)

var domainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var challengeToken = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func NormalizeCertificateDomain(domain string) (string, error) {
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	if len(domain) > 253 || !strings.Contains(domain, ".") || net.ParseIP(domain) != nil {
		return "", errors.New("enter a DNS hostname without a scheme, port or wildcard")
	}
	for _, label := range strings.Split(domain, ".") {
		if !domainLabel.MatchString(label) {
			return "", errors.New("invalid certificate hostname")
		}
	}
	return domain, nil
}

type challengePublisher func(token, response string) (cleanup func(), err error)

func (m *Manager) IssueHTTP(ctx context.Context, hostname, webroot string) (model.ManagedCertificate, error) {
	return m.IssueContext(ctx, IssueParams{Domain: hostname, Method: "acme-http"}, webroot)
}
func (m *Manager) issueACME(ctx context.Context, p IssueParams, webroot string) (model.ManagedCertificate, error) {
	var result model.ManagedCertificate
	dns := p.Method == "acme-dns"
	hostname := strings.TrimSpace(p.Domain)
	base := hostname
	if dns {
		base = strings.TrimPrefix(base, "*.")
	}
	domain, err := NormalizeCertificateDomain(base)
	if err != nil {
		return result, err
	}
	zoneHost := domain
	var publish challengePublisher
	var cleanup func()
	if dns {
		if p.DnsProvider != "cloudflare" {
			return result, errors.New("DNS verification requires Cloudflare")
		}
		if strings.HasPrefix(hostname, "*.") {
			domain = "*." + domain
		}
		token := strings.TrimSpace(p.DnsApiToken)
		if token == "" {
			token = strings.TrimSpace(os.Getenv("OPENMILI_CF_DNS_TOKEN"))
		}
		if token == "" {
			return result, errors.New("Cloudflare DNS token required")
		}
		publish = cloudflarePublisher(ctx, zoneHost, token)
	} else {
		publish, cleanup, err = openHTTPChallenge(domain, webroot)
		if err != nil {
			return result, err
		}
		defer cleanup()
	}
	p.Domain = domain
	p.CA = "Let's Encrypt"

	account, err := m.acmeAccountKey()
	if err != nil {
		return result, err
	}
	client := &acme.Client{Key: account, DirectoryURL: acme.LetsEncryptURL}
	if _, err := client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return result, fmt.Errorf("register ACME account: %w", err)
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(domain))
	if err != nil {
		return result, fmt.Errorf("open ACME order: %w", err)
	}
	for _, url := range order.AuthzURLs {
		if err := completeChallenge(ctx, client, url, publish, dns); err != nil {
			return result, err
		}
	}
	order, err = client.WaitOrder(ctx, order.URI)
	if err != nil {
		return result, fmt.Errorf("wait for ACME order: %w", err)
	}
	var key crypto.Signer
	if p.KeyType == "RSA-2048" {
		key, err = rsa.GenerateKey(rand.Reader, 2048)
	} else {
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		return result, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{domain}}, key)
	if err != nil {
		return result, err
	}
	chain, _, err := client.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return result, fmt.Errorf("finalize ACME order: %w", err)
	}
	var certificate []byte
	for _, der := range chain {
		certificate = append(certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	data, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return result, err
	}
	cert, err := m.savePair(p, certificate, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: data}), true)
	if dns && os.Getenv("OPENMILI_CF_DNS_TOKEN") == "" {
		cert.AutoRenew = false
	}
	return cert, err
}
func completeChallenge(ctx context.Context, client *acme.Client, url string, publish challengePublisher, dns bool) error {
	kind := "http-01"
	if dns {
		kind = "dns-01"
	}
	authorization, err := client.GetAuthorization(ctx, url)
	if err != nil {
		return err
	}
	if authorization.Status == acme.StatusValid {
		return nil
	}
	for _, challenge := range authorization.Challenges {
		if challenge.Type != kind {
			continue
		}
		if !challengeToken.MatchString(challenge.Token) {
			return errors.New("invalid HTTP-01 challenge token")
		}
		var response string
		if dns {
			response, err = client.DNS01ChallengeRecord(challenge.Token)
		} else {
			response, err = client.HTTP01ChallengeResponse(challenge.Token)
		}
		if err != nil {
			return err
		}
		cleanup, err := publish(challenge.Token, response)
		if err != nil {
			return err
		}
		defer cleanup()
		if _, err := client.Accept(ctx, challenge); err != nil {
			return fmt.Errorf("start %s challenge: %w", kind, err)
		}
		if _, err := client.WaitAuthorization(ctx, url); err != nil {
			return fmt.Errorf("%s validation failed: %w", kind, err)
		}
		return nil
	}
	return fmt.Errorf("certificate authority did not offer %s", kind)
}

func openHTTPChallenge(domain, webroot string) (challengePublisher, func(), error) {
	if webroot != "" {
		return openWebrootChallenge(webroot)
	}
	listener, err := net.Listen("tcp", ":80")
	if err != nil {
		return nil, nil, fmt.Errorf("open TCP port 80 for HTTP-01: %w", err)
	}
	state := &http01Handler{host: domain, responses: make(map[string]string)}
	server := &http.Server{Handler: state, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	return state.publish, func() { _ = listener.Close(); _ = server.Close() }, nil
}

func openWebrootChallenge(webroot string) (challengePublisher, func(), error) {
	root, err := os.OpenRoot(webroot)
	if err != nil {
		return nil, nil, err
	}
	const dir = ".well-known/acme-challenge"
	if err := root.MkdirAll(dir, 0o755); err != nil {
		_ = root.Close()
		return nil, nil, err
	}
	return func(token, response string) (func(), error) {
		path := dir + "/" + token
		file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return nil, err
		}
		_, writeErr := file.WriteString(response)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			_ = root.Remove(path)
			return nil, err
		}
		return func() { _ = root.Remove(path) }, nil
	}, func() { _ = root.Close() }, nil
}

type http01Handler struct {
	host      string
	mu        sync.RWMutex
	responses map[string]string
}

func (h *http01Handler) publish(token, response string) (func(), error) {
	path := "/.well-known/acme-challenge/" + token
	h.mu.Lock()
	h.responses[path] = response
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.responses, path)
		h.mu.Unlock()
	}, nil
}

func (h *http01Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	h.mu.RLock()
	response, ok := h.responses[r.URL.Path]
	h.mu.RUnlock()
	if !ok || !strings.EqualFold(host, h.host) || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(response))
}

func encodeECKey(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
}

func (m *Manager) acmeAccountKey() (*ecdsa.PrivateKey, error) {
	dir := filepath.Join(m.certsDir, "_acme")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "account.key")
	read := func() (*ecdsa.PrivateKey, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, errors.New("invalid ACME account key")
		}
		return x509.ParseECPrivateKey(block.Bytes)
	}
	if key, err := read(); !errors.Is(err, os.ErrNotExist) {
		return key, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	data, err := encodeECKey(key)
	if err != nil {
		return nil, err
	}
	temp, err := os.CreateTemp(dir, "account-*.tmp")
	if err != nil {
		return nil, err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return nil, err
	}
	if err := os.Link(temp.Name(), path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return read()
		}
		return nil, err
	}
	return key, nil
}
