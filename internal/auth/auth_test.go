package auth

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestPasswordAndJWT(t *testing.T) {
	hash, err := HashPassword("StrongPass#2026")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(hash, "StrongPass#2026") {
		t.Fatal("VerifyPassword returned false for matching password")
	}
	if VerifyPassword(hash, "wrong-pass") {
		t.Fatal("VerifyPassword returned true for wrong password")
	}

	secret := []byte("0123456789abcdef0123456789abcdef")
	tok, err := IssueJWT(secret, "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueJWT: %v", err)
	}
	claims, err := ParseJWT(secret, tok)
	if err != nil {
		t.Fatalf("ParseJWT: %v", err)
	}
	if claims.Sub != "admin" {
		t.Fatalf("expected sub=admin, got %q", claims.Sub)
	}

	if _, err := ParseJWT(secret, tok+"tamper"); err == nil {
		t.Fatal("expected tampered token error")
	}
}

func TestTOTP(t *testing.T) {
	sec := RandomBase32Secret(20)
	now := time.Unix(1735689600, 0).UTC()
	code, err := GenerateTOTP(sec, now)
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	if !VerifyTOTP(sec, code, now) {
		t.Fatal("VerifyTOTP rejected valid current code")
	}
	if !VerifyTOTP(sec, code, now.Add(25*time.Second)) {
		t.Fatal("VerifyTOTP failed within 1-step skew tolerance")
	}
	if VerifyTOTP(sec, "000000", now) && code != "000000" {
		t.Fatal("VerifyTOTP accepted invalid code")
	}
}

func TestGuardWhitelistAndFail2ban(t *testing.T) {
	wl := "112.96.0.0/16, 240e:390::/32"
	if !IsIPAllowed(wl, "112.96.184.22") {
		t.Fatal("expected IPv4 inside CIDR to be allowed")
	}
	if !IsIPAllowed(wl, "240e:390:6a14::1") {
		t.Fatal("expected IPv6 inside CIDR to be allowed")
	}
	if IsIPAllowed(wl, "127.0.0.1") || !IsIPAllowed(wl+",127.0.0.1", "127.0.0.1") {
		t.Fatal("loopback must be explicitly included in the whitelist")
	}
	if IsIPAllowed(wl, "8.8.8.8") {
		t.Fatal("expected 8.8.8.8 outside CIDR to be denied")
	}

	g := NewGuard()
	now := time.Now()
	for i := 0; i < 2; i++ {
		if g.RecordFailure("198.51.100.7", 3, 15, now) {
			t.Fatalf("did not expect ban before threshold on attempt %d", i+1)
		}
	}
	if !g.RecordFailure("198.51.100.7", 3, 15, now) {
		t.Fatal("expected ban on 3rd failure")
	}
	if banned, _ := g.IsBanned("198.51.100.7", now.Add(5*time.Minute)); !banned {
		t.Fatal("expected IP to still be banned after 5m")
	}
	if banned, _ := g.IsBanned("198.51.100.7", now.Add(16*time.Minute)); banned {
		t.Fatal("expected ban to expire after 15m")
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.5:54321"
	if got := ClientIP(req); got != "203.0.113.5" {
		t.Fatalf("unexpected ClientIP: %s", got)
	}
}

func TestClientIPTrustsOnlyConfiguredProxyHops(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.3:51720"
	req.Header.Set("X-Forwarded-For", "198.51.100.25, 10.0.0.2")
	trusted := netip.MustParsePrefix("10.0.0.0/28")
	if got := ClientIP(req); got != "10.0.0.3" {
		t.Fatalf("direct connection client = %q, want socket peer", got)
	}
	if got := ClientIP(req, trusted); got != "198.51.100.25" {
		t.Fatalf("proxied client = %q, want forwarded client", got)
	}
	req.Header.Del("X-Forwarded-For")
	if got := ClientIP(req, trusted); got != "" {
		t.Fatalf("client IP should be unknown when the trusted proxy sends no client address, got %q", got)
	}
}
