package core

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// IsPublicIP also excludes shared carrier addresses, benchmark ranges (often
// used for locally synthesized DNS answers), and documentation networks.
func IsPublicIP(raw string) bool {
	ip, err := netip.ParseAddr(raw)
	if err != nil || ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range specialNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("3fff::/20"),
}

// Never use an HTTP proxy's IP, follow redirects or send any panel data.
// A single service cannot choose the URL at which an admin will sign in.
func publicAddress(ctx context.Context, ipv6 bool) string {
	network := "tcp4"
	urls := []string{"https://api.ipify.org", "https://checkip.amazonaws.com", "https://ipv4.icanhazip.com"}
	if ipv6 {
		network = "tcp6"
		urls = []string{"https://api6.ipify.org", "https://ipv6.icanhazip.com", "https://ifconfig.co/ip"}
	}
	dialer := &net.Dialer{}
	transport := &http.Transport{
		DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16384,
		DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
	}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return agreedAddress(ctx, client, urls, ipv6)
}

func agreedAddress(ctx context.Context, client *http.Client, urls []string, ipv6 bool) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	results := make(chan string, len(urls))
	for _, url := range urls {
		go func() {
			value := ""
			defer func() { results <- value }()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return
			}
			data, err := io.ReadAll(io.LimitReader(resp.Body, 65))
			if err != nil || len(data) > 64 {
				return
			}
			ip, err := netip.ParseAddr(strings.TrimSpace(string(data)))
			if err == nil && ip.Is6() == ipv6 && !ip.Is4In6() && IsPublicIP(ip.String()) {
				value = ip.String()
			}
		}()
	}
	votes := make(map[string]int)
	for range urls {
		select {
		case value := <-results:
			if value != "" {
				votes[value]++
				if votes[value] >= 2 {
					return value
				}
			}
		case <-ctx.Done():
			return ""
		}
	}
	return ""
}

// The wizard, menu, Docker health check and running panel share short-lived
// observations. Never turn a discovered address into a permanent host override.
func DetectAddresses(ctx context.Context, dir string) (string, string) {
	v4, v6 := LocalAddresses()
	return detectAddresses(ctx, dir, v4, v6, publicAddress)
}

func detectAddresses(ctx context.Context, dir, v4, v6 string, probe func(context.Context, bool) string) (string, string) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	detect := func(local string, ipv6 bool, file string) string {
		if local == "" || IsPublicIP(local) {
			return local
		}
		path := filepath.Join(dir, file)
		if stat, err := os.Stat(path); err == nil && stat.Mode().IsRegular() && stat.Size() <= 128 {
			age := time.Since(stat.ModTime())
			if age >= 0 && age < 15*time.Minute {
				if raw, err := os.ReadFile(path); err == nil {
					source, addr, ok := strings.Cut(string(raw), " ")
					if ok && source == local {
						if addr == "" && age < time.Minute {
							return local
						}
						if ip, err := netip.ParseAddr(addr); err == nil && ip.Is6() == ipv6 && !ip.Is4In6() && IsPublicIP(addr) {
							return addr
						}
					}
				}
			}
		}
		if ctx.Err() != nil {
			return local
		}
		addr := probe(ctx, ipv6)
		if tmp, err := os.CreateTemp(dir, ".mili-ip-*"); err == nil {
			defer os.Remove(tmp.Name())
			_, err = tmp.WriteString(local + " " + addr)
			if tmp.Close() == nil && err == nil {
				_ = os.Rename(tmp.Name(), path)
			}
		}
		if addr == "" {
			return local
		}
		return addr
	}
	return detect(v4, false, "public-ipv4.cache"), detect(v6, true, "public-ipv6.cache")
}
