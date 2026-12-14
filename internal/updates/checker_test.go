package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(status int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
}
func fixtureChecker(t *testing.T, transport testTransport) *Checker {
	t.Helper()
	c := New(Source{Repo: "Example/Panel"}, "v1.9.0", func() (string, bool) { return "1.12.9", true }, t.TempDir())
	c.client.HTTP.Transport = transport
	return c
}
func TestVersionOrdering(t *testing.T) {
	for _, tc := range [][3]string{{"v1.9.0", "1.10.0", "available"}, {"v1.2.0-rc.1", "v1.2.0", "available"}, {"v1.2.3+custom", "1.2.3", "current"}, {"1.18.1", "1.18.0", "ahead"}, {"dev", "1.18.0", "unknown"}, {"", "1.18.0", "unknown"}, {"1.2.3", "typo", "unknown"}} {
		if got := Compare(tc[0], tc[1]); got != tc[2] {
			t.Errorf("%v got %s", tc, got)
		}
	}
}
func TestCheckIndependentRefreshAndCache(t *testing.T) {
	var panelCount, coreCount atomic.Int32
	c := fixtureChecker(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected request")
		}
		if strings.Contains(r.URL.Path, "Example/Panel") {
			if panelCount.Add(1) == 1 {
				return reply(404, "")
			}
			return reply(200, `{"tag_name":"v1.10.0"}`)
		}
		if coreCount.Add(1) > 1 {
			return nil, errors.New("offline")
		}
		return reply(200, `{"tag_name":"v1.13.0"}`)
	})
	ctx := context.Background()
	r := c.Check(ctx, false)
	if r.Panel.Problem != "unpublished" || r.Core.State != "available" || r.Core.Latest != "v1.13.0" {
		t.Fatal(r)
	}
	if d := c.next[1].Sub(c.next[0]); d != 5*time.Hour {
		t.Fatalf("retry schedule: %s", d)
	}
	if got, ok := c.Cached(); !ok || got.Core.State != "available" || got.Core.Tag != "" {
		t.Fatalf("missing or unsafe menu cache: %+v", got)
	}
	c.Check(ctx, false)
	if coreCount.Load() != 1 || panelCount.Load() != 1 {
		t.Fatal("cache was not used")
	}
	c.next[0] = time.Now().Add(-time.Second)
	r = c.Check(ctx, false)
	if r.Panel.State != "available" || panelCount.Load() != 2 || coreCount.Load() != 1 {
		t.Fatal("retry contacted the other repository")
	}
	r = c.Check(ctx, true)
	if r.Core.State != "error" || r.Core.Problem != "network" || r.Core.Latest != "v1.13.0" || r.Core.Digest != "" || r.Core.Tag != "" {
		t.Fatal("stale data used for upgrade", r)
	}
	c.Check(ctx, true)
	if coreCount.Load() != 2 || panelCount.Load() != 3 {
		t.Fatal("forced refresh not throttled")
	}
	raw, _ := json.Marshal(Report{Repository: "Example/Panel", CheckedAt: time.Now().Add(-8 * time.Hour).Format(time.RFC3339)})
	if err := os.WriteFile(c.cache, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Cached(); ok {
		t.Fatal("stale menu cache")
	}
}
func TestConcurrentChecksAndCancellation(t *testing.T) {
	var calls atomic.Int32
	gate := make(chan struct{})
	started := make(chan struct{}, 2)
	c := fixtureChecker(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		started <- struct{}{}
		select {
		case <-gate:
			return reply(200, `{"tag_name":"v1.15.0"}`)
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := c.Check(context.Background(), true)
			if got.Panel.State != "available" || got.Core.State != "available" {
				t.Errorf("unexpected concurrent result %+v", got)
			}
		}()
	}
	<-started
	<-started
	if !c.Snapshot().Checking {
		t.Fatal("check did not expose pending state")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.Check(ctx, true)
	close(gate)
	wg.Wait()
	if calls.Load() != 2 || c.Snapshot().Checking {
		t.Fatal(calls.Load())
	}
}
func TestAutomaticCheckStartsWithoutUserAndStops(t *testing.T) {
	seen := make(chan struct{}, 2)
	c := fixtureChecker(t, func(r *http.Request) (*http.Response, error) {
		seen <- struct{}{}
		return reply(200, `{"tag_name":"v1.9.0"}`)
	})
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan struct{})
	go func() { c.Run(ctx); close(done) }()
	for i := 0; i < 2; i++ {
		select {
		case <-seen:
		case <-time.After(3 * time.Second):
			t.Fatal("startup did not check both releases")
		}
	}
	stop()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("schedule leaked after shutdown")
	}
}
func TestReleaseFiltersAndDigest(t *testing.T) {
	c := NewClient()
	hash := strings.Repeat("a", 64)
	for _, tc := range []struct {
		code          int
		body, problem string
	}{{200, `{"tag_name":"v2.0.0","draft":true}`, "invalid"}, {200, `{"tag_name":"v2.0.0","prerelease":true}`, "invalid"}, {200, `{"tag_name":"v2.0.0-rc.1"}`, "invalid"}, {200, `{"tag_name":"../../latest"}`, "invalid"}, {200, "bad json", "invalid"}, {429, "", "limited"}, {500, "", "network"}} {
		c.HTTP.Transport = testTransport(func(*http.Request) (*http.Response, error) { return reply(tc.code, tc.body) })
		if _, problem := c.lookup(context.Background(), Source{Repo: CoreRepo}, "latest"); problem != tc.problem {
			t.Fatal(tc, problem)
		}
	}
	body := fmt.Sprintf(`{"tag_name":"v1.16.0","assets":[{"name":"sing-box-1.16.0-linux-amd64%s.tar.gz","digest":"sha256:%s"}]}`, linuxSuffix(), hash)
	c.HTTP.Transport = testTransport(func(r *http.Request) (*http.Response, error) { return reply(200, body) })
	version, digest, err := c.ResolveCore(context.Background(), "latest", "amd64", "")
	if err != nil || version != "1.16.0" || digest != hash {
		t.Fatal(version, digest, err)
	}
	for _, pair := range [][2]string{{"latest", "arm64"}, {"1.15.0", "amd64"}, {"latest", "invalid"}, {"v01.2.3", "amd64"}} {
		if _, _, err = c.ResolveCore(context.Background(), pair[0], pair[1], ""); err == nil {
			t.Fatal("unverified archive", pair)
		}
	}
	if _, _, err = c.ResolveCore(context.Background(), "latest", "amd64", strings.Repeat("1", 64)); err == nil {
		t.Fatal("mismatched pin allowed")
	}
	if _, _, err = c.ResolveCore(context.Background(), "1.11.4", "arm64", hash); err != nil {
		t.Fatal(err)
	}
}
func TestCustomPanelSourceAndMissingCore(t *testing.T) {
	s := PanelSource("", "", "https://github.com/Example/Custom/releases/latest/download/")
	if s.Repo != "Example/Custom" || s.Base != "" {
		t.Fatal(s)
	}
	c := New(PanelSource("", "", "https://downloads.example.com/mili/"), "dev", func() (string, bool) { return "", false }, t.TempDir())
	c.client.HTTP.Transport = testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "downloads.example.com" {
			if r.URL.Path != "/mili/version.txt" {
				t.Error(r.URL.Path)
			}
			return reply(200, "v2.3.4\n")
		}
		return reply(200, `{"tag_name":"v1.20.0"}`)
	})
	r := c.Check(context.Background(), false)
	if r.Panel.State != "unknown" || r.Panel.Latest != "v2.3.4" || r.Core.State != "missing" || r.Core.Current != "" {
		t.Fatal(r)
	}
	for _, source := range []Source{{Base: "http://plain.invalid"}, {Repo: "bad/../path"}, {Repo: "a/b?x=1"}} {
		if _, err := c.client.lookup(context.Background(), source, "latest"); err != "source" {
			t.Errorf("accepted invalid source %+v", source)
		}
	}
}
