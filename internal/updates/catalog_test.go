package updates

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

func catalogRelease(version, arch string) string {
	return fmt.Sprintf(`{"tag_name":"v%s","assets":[{"name":"sing-box-%s-linux-%s.tar.gz","digest":"sha256:%s"}]}`, version, version, arch+linuxSuffix(), strings.Repeat("7", 64))
}

func TestCoreVersionsFiltersCacheAndExactTag(t *testing.T) {
	arch := Architecture()
	stable := func(v string) string { return catalogRelease(v, arch) }
	first := []string{stable("1.9.9"), stable("1.9.9"), stable("1.10.1"), catalogRelease("2.3.0", "wrong"), stable("1.11.0-beta.1"), stable("1.10.02"),
		strings.Replace(stable("1.10.3"), "sha256:", "sha1:", 1),
		strings.Replace(stable("1.11.2"), "{", `{"draft":true,`, 1),
		strings.Replace(stable("1.11.5"), "{", `{"prerelease":true,`, 1)}
	for len(first) < 20 {
		first = append(first, `{"tag_name":"v1.10.4"}`)
	}
	calls := 0
	c := fixtureChecker(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.github.com" || r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("not a public request")
		}
		switch r.URL.RequestURI() {
		case "/repos/SagerNet/sing-box/releases?per_page=20&page=1":
			if calls > 2 {
				return reply(429, "")
			}
			return reply(200, "["+strings.Join(first, ",")+"]")
		case "/repos/SagerNet/sing-box/releases?per_page=20&page=2":
			return reply(200, "["+stable("1.10.0")+"]")
		case "/repos/SagerNet/sing-box/releases/tags/v1.8.0":
			return reply(200, stable("1.8.0"))
		case "/repos/SagerNet/sing-box/releases/tags/v1.9.0":
			return reply(200, stable("1.9.1"))
		case "/repos/SagerNet/sing-box/releases/tags/v1.7.0":
			return reply(200, catalogRelease("1.7.0", "other"))
		default:
			return reply(404, "")
		}
	})
	ctx := context.Background()
	for range 2 {
		list := c.CoreVersions(ctx)
		if list.Problem != "" || list.Arch != arch || !slices.Equal(list.Versions, []string{"v1.10.1", "v1.10.0", "v1.9.9"}) {
			t.Fatalf("invalid catalog %+v", list)
		}
	}
	for _, target := range []string{"latest", "keep", "1.9.9", "v1.10.0"} {
		if problem := c.VerifyTarget(ctx, target); problem != "" {
			t.Error(target, problem)
		}
	}
	if calls != 2 {
		t.Fatal("cached versions should not require another request", calls)
	}
	for target, want := range map[string]string{"1.8.0": "", "1.9.0": "invalid", "v1.7.0": "unpublished", "v1.6.0": "unpublished", "1.1.1-rc.1": "invalid"} {
		if problem := c.VerifyTarget(ctx, target); problem != want {
			t.Errorf("%s: got %q, want %q", target, problem, want)
		}
	}
	c.catalog.expires = time.Time{}
	if got := c.CoreVersions(ctx); got.Problem != "limited" || len(got.Versions) != 3 {
		t.Fatal("missing stale indication", got)
	}
	if got := c.VerifyTarget(ctx, "1.10.0"); got != "unpublished" {
		t.Fatal("trusted a stale list", got)
	}
}

func TestCatalogDoesNotBlockAnExactVersion(t *testing.T) {
	gate := make(chan struct{})
	started := make(chan struct{})
	c := fixtureChecker(t, func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/tags/v1.9.9") {
			return reply(200, catalogRelease("1.9.9", Architecture()))
		}
		close(started)
		<-gate
		return reply(200, "["+catalogRelease("1.10.0", Architecture())+"]")
	})
	done := make(chan CoreCatalog, 1)
	go func() { done <- c.CoreVersions(context.Background()) }()
	<-started
	resolved := make(chan string, 1)
	go func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if c.CoreVersions(ctx).Problem != "network" {
			resolved <- "cancellation ignored"
			return
		}
		resolved <- c.VerifyTarget(context.Background(), "1.9.9")
	}()
	select {
	case err := <-resolved:
		if err != "" {
			t.Error(err)
		}
	case <-time.After(2 * time.Second):
		t.Error("manual target blocked by catalog")
	}
	close(gate)
	if got := <-done; got.Problem != "" || len(got.Versions) != 1 {
		t.Fatal(got)
	}
}

func TestCoreTarget(t *testing.T) {
	for raw, want := range map[string]string{"": "latest", "latest": "latest", "keep": "keep", "v1.12.0": "1.12.0", "0.7.8": "0.7.8", "v1.2": "", "1.2.3-alpha": "", "v01.0.0": "", "v1.1.2\n": "", "1.2.3;": "", "1.2." + strings.Repeat("9", 85): ""} {
		if got, ok := CoreTarget(raw); got != want || ok != (want != "") {
			t.Errorf("%q normalized to %q (%t)", raw, got, ok)
		}
	}
}
