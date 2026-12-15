package core

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAddressConsensus(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.23.4.7", "100.65.0.1", "169.254.0.1", "::1", "172.18.0.2", "2001:db8::1", "fc00::1", "192.0.2.10", "198.18.0.1", "::ffff:192.168.1.1", "8.8.8.8\nBAD=1", "bad"} {
		if IsPublicIP(ip) {
			t.Errorf("accepted %q", ip)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/v4":
			fmt.Fprintln(w, "8.8.8.8")
		case "/other":
			fmt.Fprintln(w, "1.1.1.1")
		case "/bad":
			fmt.Fprintln(w, "8.8.8.8\nUSERNAME=override")
		case "/large":
			fmt.Fprintln(w, strings.Repeat(" ", 64)+"8.8.8.8")
		case "/error":
			w.WriteHeader(500)
			fmt.Fprintln(w, "8.8.8.8")
		case "/local":
			fmt.Fprintln(w, "10.0.0.2")
		case "/v6":
			fmt.Fprintln(w, "2606:4700:4700::1111")
		case "/slow":
			<-req.Context().Done()
		}
	}))
	defer server.Close()
	for _, test := range []struct {
		paths, expected string
		ipv6            bool
	}{
		{"v4 other v4", "8.8.8.8", false}, {"v4 v4 slow", "8.8.8.8", false},
		{"v4 other error", "", false}, {"v4 bad large", "", false}, {"local local v4", "", false},
		{"v6 v6 v4", "", false}, {"v6 v6 v4", "2606:4700:4700::1111", true},
	} {
		var urls []string
		for _, path := range strings.Fields(test.paths) {
			urls = append(urls, server.URL+"/"+path)
		}
		if got := agreedAddress(t.Context(), server.Client(), urls, test.ipv6); got != test.expected {
			t.Errorf("%s got %q", test.paths, got)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := agreedAddress(ctx, server.Client(), []string{server.URL + "/slow"}, false); got != "" {
		t.Fatal("cancelled probe returned an address")
	}
}

func TestNATDetectionCacheAndFallback(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	external := "8.8.4.4"
	test := func(input, expect string, n int) {
		t.Helper()
		got, _ := detectAddresses(t.Context(), dir, input, "", func(context.Context, bool) string { calls++; return external })
		if got != expect || calls != n {
			t.Fatalf("input %s got %s, probes %d", input, got, calls)
		}
	}
	test("", "", 0)
	test("1.1.1.1", "1.1.1.1", 0)
	test("10.23.4.7", "8.8.4.4", 1)
	test("10.23.4.7", "8.8.4.4", 1)
	external = "1.1.1.1"
	test("10.23.4.8", "1.1.1.1", 2)
	cache := filepath.Join(dir, "public-ipv4.cache")
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(cache, then, then); err != nil {
		t.Fatal(err)
	}
	external = ""
	test("10.23.4.8", "10.23.4.8", 3)
	test("10.23.4.8", "10.23.4.8", 3)
	if err := os.WriteFile(cache, []byte("10.23.4.8 8.8.8.8\nUSERNAME=oops"), 0600); err != nil {
		t.Fatal(err)
	}
	test("10.23.4.8", "10.23.4.8", 4)
}
