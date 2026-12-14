package updates

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/openmili/openmili-vpn/internal/edition"
)

func TestDownloadManifestUsesOnlyCurrentReleaseMetadata(t *testing.T) {
	var calls atomic.Int32
	var failed atomic.Bool
	hash := strings.Repeat("a", 64)
	c := fixtureChecker(t, func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if failed.Load() {
			return reply(503, "")
		}
		if strings.Contains(req.URL.Path, "Example/Panel") {
			return reply(200, fmt.Sprintf(`{"tag_name":"v1.10.0","assets":[{"name":"openmili-panel-linux-amd64","digest":"sha256:%s","browser_download_url":"https://bad.example/redirect"},{"name":"openmili-panel-lite-linux-amd64","digest":"sha256:%s"}]}`, hash, hash))
		}
		if strings.HasSuffix(req.URL.Path, "/tags/v1.7.2") {
			return reply(200, catalogRelease("1.7.2", "amd64"))
		}
		if !strings.HasSuffix(req.URL.Path, "/latest") {
			return reply(404, "")
		}
		return reply(200, fmt.Sprintf(`{"tag_name":"v1.12.9","assets":[{"name":"sing-box-1.12.9-windows-amd64.zip","digest":"sha256:%s"},{"name":"sing-box-1.12.9-linux-arm64.tar.gz","digest":"not-a-digest"},{"name":"sing-box-1.12.9-linux-amd64%s.tar.gz","digest":"sha256:%s"},{"name":"other.zip","digest":"sha256:%s"}]}`, hash, linuxSuffix(), hash, hash))
	})
	ctx := context.Background()
	c.Check(ctx, false)
	for _, target := range []string{"latest", "keep", "1.12.9"} {
		manifest := c.Downloads(ctx, target)
		if len(manifest.Files) != 5 || manifest.Problem != "" || manifest.Platform == "" {
			t.Fatalf("bad manifest %+v", manifest)
		}
		for _, file := range manifest.Files {
			if file.Component == "panel" && file.Platform != "" && !strings.HasSuffix(file.URL, "/"+edition.PanelPrefix+file.Platform) {
				t.Fatal("wrong edition", file.URL)
			}
			if !strings.HasPrefix(file.URL, "https://github.com/") || strings.Contains(file.URL, "latest") || !strings.Contains(file.URL, file.Version) || file.Platform != "" && file.SHA256 != hash || file.Platform == "linux-arm64" {
				t.Fatal(file)
			}
		}
	}
	if calls.Load() != 2 {
		t.Fatal("unexpected upstream fetch", calls.Load())
	}
	for range 2 {
		d := c.Downloads(ctx, "v1.7.2")
		if len(d.Files) != 4 || d.Files[2].Version != "v1.7.2" || d.Files[2].Platform != "linux-amd64" {
			t.Fatal(d)
		}
	}
	if calls.Load() != 3 {
		t.Fatal("unnecessary repeat lookup")
	}
	if d := c.Downloads(ctx, "../../untrusted"); len(d.Files) != 2 || d.Problem == "" || calls.Load() != 3 {
		t.Fatal(d)
	}
	if d := c.Downloads(ctx, "2.99.0"); len(d.Files) != 2 || d.Problem != "unpublished" {
		t.Fatal(d)
	}
	failed.Store(true)
	c.Check(ctx, true)
	if d := c.Downloads(ctx, "latest"); len(d.Files) != 0 || d.Problem == "" {
		t.Fatal("stale link", d)
	}
	if c.Snapshot().Core.Latest == "" {
		t.Fatal("last known version must remain visible")
	}
}

func TestDownloadMirrorsAndReleaseTrust(t *testing.T) {
	for _, value := range []string{"http://insecure.test/", "https://user:pass@private.test/", "https://example.test/token/", "https://example.test/?access=abc", "https://example.test/#abc", "javascript:noop()"} {
		t.Setenv("OPENMILI_MIRROR", value)
		if DownloadMirror("") != "" {
			t.Fatal("unsafe mirror exposed")
		}
	}
	t.Setenv("OPENMILI_MIRROR", "https://mirror.example.test")
	if DownloadMirror("") != "https://mirror.example.test/" {
		t.Fatal("missing mirror")
	}
	for _, source := range []Source{{Repo: "example/../bad"}, {Repo: "Example/Panel", Base: "https://private.test/secret"}} {
		if files := (Release{Tag: "v1.2.3"}).downloads(source, false); len(files) > 0 {
			t.Fatal(files)
		}
	}
	for _, rel := range []Release{{Tag: "v1.2.3", Draft: true}, {Tag: "v1.2.3", Prerelease: true}, {Tag: "../unsafe"}} {
		if files := rel.downloads(Source{Repo: CoreRepo}, true); len(files) > 0 {
			t.Fatal(files)
		}
	}
}
