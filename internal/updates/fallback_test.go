package updates

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestRateLimitedGitHub(t *testing.T) {
	original := coreManifest
	t.Cleanup(func() { coreManifest = original })
	hash := strings.Repeat("1", 64)
	var assets []string
	for _, arch := range []string{"amd64", "arm64", "armv7", "386"} {
		for _, suffix := range []string{"", "-musl"} {
			assets = append(assets, fmt.Sprintf(`{"name":"sing-box-1.9.0-linux-%s%s.tar.gz","digest":"sha256:%s"}`, arch, suffix, hash))
		}
	}
	coreManifest = `{"tag_name":"v1.9.0","assets":[` + strings.Join(assets, ",") + "]}"
	dst := "https://github.com/" + CoreRepo + "/releases/tag/v1.9.0"
	c := NewClient()
	c.HTTP.Transport = testTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "api.github.com" {
			return reply(403, "")
		}
		if req.Method != http.MethodHead || req.URL.Host != "github.com" || !strings.HasSuffix(req.URL.Path, "/releases/latest") {
			t.Fatal(req.URL)
		}
		r, e := reply(302, "")
		r.Header.Set("Location", dst)
		return r, e
	})
	ctx := context.Background()
	v, sha, err := c.ResolveCore(ctx, "latest", "amd64", "")
	if err != nil || v != "1.9.0" || sha != hash {
		t.Fatal(v, sha, err)
	}
	for _, dest := range []string{"https://example.com/releases/tag/v1.9.0", "https://github.com/other/repo/releases/tag/v1.9.0", "https://github.com/" + CoreRepo + "/releases/tag/v2.0.0-rc.1", "https://github.com/" + CoreRepo + "/releases/tag/v2.0.0"} {
		dst = dest
		if _, p := c.lookup(ctx, Source{Repo: CoreRepo}, "latest"); p != "limited" {
			t.Fatal("unverified metadata accepted", dest)
		}
	}
	if v, sha, err = c.ResolveCore(ctx, "latest", "arm64", ""); err != nil || v != "1.9.0" || sha != hash {
		t.Fatal("installer fallback failed")
	}
	if _, _, err = c.ResolveCore(ctx, "1.8.0", "amd64", ""); err == nil {
		t.Fatal("explicit target changed")
	}
	if _, _, err = c.ResolveCore(ctx, "latest", "amd64", strings.Repeat("b", 64)); err == nil {
		t.Fatal("pinned digest ignored")
	}
	dst = "https://github.com/Example/Panel/releases/tag/v1.10.0"
	if r, p := c.lookup(ctx, Source{Repo: "Example/Panel"}, "latest"); p != "" || r.Tag != "v1.10.0" || len(r.Assets) != 0 {
		t.Fatal("panel redirect", r, p)
	}
	coreManifest = "broken"
	if _, _, err = c.ResolveCore(ctx, "latest", "amd64", ""); err == nil {
		t.Fatal("corrupt metadata accepted")
	}
}
