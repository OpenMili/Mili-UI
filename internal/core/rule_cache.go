package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/model"
)

const maxRuleBytes = 32 << 20

// Hash while writing. A failed or oversized response never replaces the active rule set.
func streamRule(dst io.Writer, src io.Reader, limit int64) (string, error) {
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, hash), io.LimitReader(src, limit+1))
	if err != nil {
		return "", err
	}
	if n == 0 || n > limit {
		return "", errors.New("invalid rule file size")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (m *Manager) ruleFile(hash string) string {
	return filepath.Join(m.store.DataDir(), "rules", hash+".data")
}
func (m *Manager) RuleSets() ([]model.RuleSetItem, error) {
	items, e := m.store.ListRuleSets()
	if e != nil {
		return nil, e
	}
	for i := range items {
		rs := &items[i]
		if len(rs.Digest) == 64 {
			if _, e := hex.DecodeString(rs.Digest); e == nil {
				file := m.ruleFile(rs.Digest)
				if st, err := os.Stat(file); err == nil && st.Mode().IsRegular() {
					rs.LocalPath = file
					continue
				}
			}
		}
		rs.VerifiedAt = ""
		rs.UpdatedAt = ""
		rs.RuleCount = 0
	}
	return items, nil
}
func publicListClient() *http.Client {
	return &http.Client{Timeout: 25 * time.Second, Transport: &http.Transport{DialContext: ruleDial, DisableKeepAlives: true}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return errors.New("too many redirects")
		}
		return ValidateRuleURL(r.URL.String())
	}}
}
func ValidateRuleURL(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" && u.Port() != "443" {
		return errors.New("use a public HTTPS rule URL")
	}
	return nil
}
func ruleDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	for _, a := range ips {
		a = a.Unmap()
		if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(a) {
			continue
		}
		conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, net.JoinHostPort(a.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("public rule host unavailable")
}

// FetchPublicList is used only for explicit admin-initiated imports. Credentials and URL parameters are never logged.
func FetchPublicList(ctx context.Context, raw string, limit int64) ([]byte, error) {
	if err := ValidateRuleURL(raw); err != nil {
		return nil, err
	}
	c := publicListClient()
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil, errors.New("invalid source URL")
	}
	req.Header.Set("Accept", "text/plain")
	resp, err := c.Do(req)
	if err != nil {
		return nil, errors.New("subscription request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("subscription HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit {
		return nil, errors.New("invalid subscription size")
	}
	return data, nil
}
func (m *Manager) prepareRuleFile(ctx context.Context, rs model.RuleSetItem) (model.RuleSetItem, error) {
	if err := ValidateRuleURL(rs.URL); err != nil {
		return rs, err
	}
	if rs.Format != "source" && rs.Format != "binary" {
		return rs, errors.New("unknown rule format")
	}
	c := publicListClient()
	req, err := http.NewRequestWithContext(ctx, "GET", rs.URL, nil)
	if err != nil {
		return rs, errors.New("invalid rule URL")
	}
	resp, e := c.Do(req)
	if e != nil {
		return rs, errors.New("unable to download rule set")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return rs, fmt.Errorf("rule download HTTP %d", resp.StatusCode)
	}
	dir := filepath.Join(m.store.DataDir(), "rules")
	if e := os.MkdirAll(dir, 0700); e != nil {
		return rs, e
	}
	tmp, e := os.CreateTemp(dir, "new-*")
	if e != nil {
		return rs, e
	}
	defer os.Remove(tmp.Name())
	digest, writeErr := streamRule(tmp, resp.Body, maxRuleBytes)
	if e = errors.Join(writeErr, tmp.Close()); e != nil {
		return rs, e
	}
	rs.Digest = digest
	file := m.ruleFile(digest)
	rs.LocalPath = tmp.Name()
	if _, ok := m.MatchSet(ctx, rs, "validation.invalid"); !ok {
		return rs, errors.New("sing-box rejected the downloaded rule set")
	}
	if _, e := os.Stat(file); e != nil {
		if e := os.Rename(tmp.Name(), file); e != nil {
			return rs, e
		}
	}
	rs.LocalPath = file
	rs.RuleCount = 0
	rs.VerifiedAt = time.Now().UTC().Format(time.RFC3339)
	rs.UpdatedAt = rs.VerifiedAt[:10]
	return rs, nil
}
func (m *Manager) MatchSet(ctx context.Context, rs model.RuleSetItem, host string) (bool, bool) {
	if !m.hasBinary() || rs.LocalPath == "" || host == "" || len(host) > 253 || strings.ContainsAny(host, "\x00\r\n") {
		return false, false
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.singboxBin, "rule-set", "match", "--format", rs.Format, "--", rs.LocalPath, host)
	edition.ConfigureCore(cmd)
	cmd.WaitDelay = time.Second
	out, e := cmd.CombinedOutput()
	return strings.Contains(string(out), "match rules.["), e == nil
}
func (m *Manager) RefreshRuleSets(ctx context.Context) ([]model.RuleSetItem, error) {
	if !m.hasBinary() {
		return nil, errors.New("sing-box is required to validate rule sets")
	}
	old, e := m.RuleSets()
	if e != nil {
		return nil, e
	}
	next := append([]model.RuleSetItem{}, old...)
	for i, item := range next {
		if !item.Enabled {
			continue
		}
		n, err := m.prepareRuleFile(ctx, item)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", item.Tag, err)
		}
		next[i] = n
	}
	m.reloadMu.Lock()
	defer m.reloadMu.Unlock()
	if err := m.store.ReplaceRuleSets(old, next); err != nil {
		return nil, err
	}
	if e := m.reloadLocked(); e != nil {
		return nil, errors.Join(e, m.store.ReplaceRuleSets(next, old))
	}
	return next, nil
}
