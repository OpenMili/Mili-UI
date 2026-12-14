package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Guard struct {
	mu       sync.Mutex
	failures map[string]*failRecord
}

type failRecord struct {
	count     int
	bannedTil time.Time
}

func NewGuard() *Guard {
	return &Guard{
		failures: make(map[string]*failRecord),
	}
}

func peerIP(remoteAddr string) netip.Addr {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	addr, _ := netip.ParseAddr(strings.Trim(host, "[]"))
	return addr.Unmap()
}

func matchesProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func FromTrustedProxy(r *http.Request, trusted []netip.Prefix) bool {
	return matchesProxy(peerIP(r.RemoteAddr), trusted)
}

func ClientIP(r *http.Request, trusted ...netip.Prefix) string {
	peer := peerIP(r.RemoteAddr)
	if !matchesProxy(peer, trusted) {
		if !peer.IsValid() {
			return ""
		}
		return peer.String()
	}
	// Each trusted proxy adds its immediate peer to the right of the chain.
	if xff := strings.Join(r.Header.Values("X-Forwarded-For"), ","); xff != "" {
		hops := strings.Split(xff, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
			if err != nil {
				return ""
			}
			addr = addr.Unmap()
			if i == 0 || !matchesProxy(addr, trusted) {
				return addr.String()
			}
		}
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
		return addr.Unmap().String()
	}
	return ""
}

func IsIPAllowed(whitelistCSV, clientIP string) bool {
	trimmed := strings.TrimSpace(whitelistCSV)
	if trimmed == "" {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()

	fields := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || unicode.IsSpace(r)
	})
	for _, entry := range fields {
		if strings.Contains(entry, "/") {
			if pfx, err := netip.ParsePrefix(entry); err == nil && pfx.Contains(addr) {
				return true
			}
		} else if ip, err := netip.ParseAddr(entry); err == nil && ip.Unmap() == addr {
			return true
		}
	}
	return false
}

func (g *Guard) IsBanned(ip string, now time.Time) (bool, time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	rec, ok := g.failures[ip]
	if !ok {
		return false, time.Time{}
	}
	if rec.bannedTil.IsZero() {
		return false, time.Time{}
	}
	if now.Before(rec.bannedTil) {
		return true, rec.bannedTil
	}
	delete(g.failures, ip)
	return false, time.Time{}
}

func (g *Guard) RecordFailure(ip string, threshold, banMinutes int, now time.Time) (bannedNow bool) {
	if threshold <= 0 {
		threshold = 5
	}
	if banMinutes <= 0 {
		banMinutes = 30
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	rec, ok := g.failures[ip]
	if !ok {
		rec = &failRecord{}
		g.failures[ip] = rec
	}
	rec.count++
	if rec.count >= threshold {
		rec.bannedTil = now.Add(time.Duration(banMinutes) * time.Minute)
		return true
	}
	return false
}

func (g *Guard) ClearFailures(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.failures, ip)
}
