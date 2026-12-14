package updates

import (
	"context"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/edition"
)

// Only offer named assets that have a single SHA-256 in release metadata.
// URLs are built from the configured repository and exact tag, never from an
// asset URL returned by an upstream or from a client-supplied download path.
type Download struct {
	Component string `json:"component"`
	Platform  string `json:"platform,omitempty"`
	Version   string `json:"version"`
	URL       string `json:"url"`
	SHA256    string `json:"sha256,omitempty"`
}

type Downloads struct {
	Platform string     `json:"platform"`
	Files    []Download `json:"files"`
	Mirror   string     `json:"mirror,omitempty"`
	Problem  string     `json:"problem,omitempty"`
}

// Only expose a public HTTPS mirror origin, never private paths or access tokens.
func DownloadMirror(configFile string) string {
	raw := os.Getenv("OPENMILI_MIRROR")
	if raw == "" {
		_, raw = installSource(configFile)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.Contains(raw, "\\") || (u.EscapedPath() != "" && u.EscapedPath() != "/") {
		return ""
	}
	return "https://" + u.Host + "/"
}

func (r Release) downloads(src Source, core bool) []Download {
	if !r.stable() || src.Base != "" || !repoPattern.MatchString(src.Repo) {
		return nil
	}
	base := "https://github.com/" + src.Repo
	component := "panel"
	if core {
		component = "core"
	}
	var items []Download
	for _, platform := range []string{"linux-amd64", "linux-arm64", "linux-armv7", "linux-386", "windows-amd64", "windows-arm64", "windows-386", "darwin-arm64", "darwin-amd64"} {
		name := edition.PanelPrefix + platform
		if core {
			ext := ".tar.gz"
			if strings.HasPrefix(platform, "windows-") {
				ext = ".zip"
			}
			if strings.HasPrefix(platform, "linux-") {
				ext = linuxSuffix() + ext
			}
			name = "sing-box-" + strings.TrimPrefix(r.Tag, "v") + "-" + platform + ext
		} else if !strings.HasPrefix(platform, "linux-") {
			continue
		}
		if digest := r.assetDigest(name); digest != "" {
			items = append(items, Download{Component: component, Platform: platform, Version: Version(r.Tag), URL: base + "/releases/download/" + r.Tag + "/" + name, SHA256: digest})
		}
	}
	return append(items, Download{Component: component, Version: Version(r.Tag), URL: base + "/archive/refs/tags/" + r.Tag + ".zip"})
}

// Exact versions outside the latest report are resolved only when the user
// opens downloads. Keep one recent result, independent of the check schedule.
type downloadCache struct {
	mu      sync.Mutex
	version string
	files   []Download
	expires time.Time
}

func (c *Checker) Downloads(ctx context.Context, preference string) Downloads {
	report := c.Snapshot()
	result := Downloads{Platform: runtime.GOOS + "-" + Architecture(), Files: []Download{}}
	result.Files = append(result.Files, report.Panel.files...)
	target, ok := CoreTarget(preference)
	if target == "keep" {
		target = strings.TrimPrefix(report.Core.Current, "v")
	}
	if !ok || target != "latest" && !stableTag(target) {
		result.Problem = "unpublished"
		return result
	}
	if target == "latest" || Version(target) == report.Core.Latest && report.Core.Problem == "" {
		result.Files = append(result.Files, report.Core.files...)
		result.Problem = report.Core.Problem
		return result
	}
	cache := &c.pinned
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.version != target || time.Now().After(cache.expires) {
		src := Source{Repo: CoreRepo}
		r, problem := c.client.lookup(ctx, src, target)
		if problem != "" {
			result.Problem = problem
			return result
		}
		cache.files = r.downloads(src, true)
		cache.version = target
		cache.expires = time.Now().Add(30 * time.Minute)
	}
	result.Files = append(result.Files, cache.files...)
	return result
}
