// Package updates resolves stable releases. It never installs or executes downloaded files.
package updates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// Tagged builds embed their own repository, including forks and renamed projects.
var DefaultRepo = "OpenMili/Mili-UI"

const CoreRepo = "SagerNet/sing-box"
const githubAPI = "https://api.github.com/repos/"

var repoPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$`)
var hashPattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
var tagPattern = regexp.MustCompile(`^v?[0-9]+[.][0-9]+[.][0-9]+$`)

func Version(raw string) string {
	v := "v" + strings.TrimPrefix(strings.TrimSpace(raw), "v")
	if !semver.IsValid(v) {
		return ""
	}
	return v
}

func Compare(current, latest string) string {
	a, b := Version(current), Version(latest)
	if a == "" || b == "" {
		return "unknown"
	}
	switch semver.Compare(a, b) {
	case -1:
		return "available"
	case 1:
		return "ahead"
	default:
		return "current"
	}
}

// Source is configured locally and cannot be supplied by a web request.
type Source struct{ Repo, Base string }

func installSource(configFile string) (base, mirror string) {
	if configFile == "" {
		return "", ""
	}
	raw, err := os.ReadFile("/etc/openmili-vpn/mili.paths")
	if err != nil {
		return "", ""
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	installConfig, err := filepath.Abs(configFile)
	if err != nil || len(lines) < 3 || filepath.Clean(lines[1]) != installConfig {
		return "", ""
	}
	if len(lines) > 3 {
		mirror = lines[3]
	}
	return strings.TrimPrefix(lines[2], mirror), mirror
}

func PanelSource(configFile, repo, base string) Source {
	if repo == "" && base == "" {
		base, _ = installSource(configFile)
	}
	base = strings.TrimRight(base, "/")
	if strings.HasPrefix(base, "https://github.com/") && strings.HasSuffix(base, "/releases/latest/download") {
		if repo == "" {
			repo = strings.TrimSuffix(strings.TrimPrefix(base, "https://github.com/"), "/releases/latest/download")
		}
		base = ""
	}
	if repo == "" {
		repo = DefaultRepo
	}
	return Source{repo, base}
}

type Release struct {
	Tag        string `json:"tag_name"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
	Assets     []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

type Client struct{ HTTP *http.Client }

func NewClient() Client {
	return Client{HTTP: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}}}
}

func (c Client) fetch(ctx context.Context, endpoint string, github bool, maxSize int64) ([]byte, string) {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, "source"
	}
	req.Header.Set("User-Agent", "Mili-UI-Update-Check")
	if github {
		req.Header.Set("Accept", "application/vnd.github+json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, "network"
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 200:
	case 404:
		return nil, "unpublished"
	case 403, 429:
		return nil, "limited"
	default:
		return nil, "network"
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil || int64(len(data)) > maxSize {
		return nil, "invalid"
	}
	return data, ""
}

func (c Client) lookup(ctx context.Context, source Source, tag string) (Release, string) {
	var release Release
	endpoint := ""
	if source.Base != "" {
		u, err := url.Parse(source.Base)
		if err != nil || u.Hostname() == "" || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return release, "source"
		}
		endpoint = source.Base + "/version.txt"
	} else {
		if !repoPattern.MatchString(source.Repo) {
			return release, "source"
		}
		endpoint = githubAPI + source.Repo + "/releases/"
		if tag == "latest" {
			endpoint += "latest"
		} else {
			if !stableTag(tag) {
				return release, "invalid"
			}
			endpoint += "tags/" + Version(tag)
		}
	}
	data, problem := c.fetch(ctx, endpoint, source.Base == "", 4<<20)
	if problem == "limited" && source.Base == "" && tag == "latest" {
		if alt, ok := c.publicLatest(ctx, source.Repo); ok {
			return alt, ""
		}
	}
	if problem != "" {
		return release, problem
	}
	if source.Base != "" {
		release.Tag = strings.TrimSpace(string(data))
	} else if json.Unmarshal(data, &release) != nil {
		return release, "invalid"
	}
	if !release.stable() {
		return Release{}, "invalid"
	}
	if tag != "latest" && Version(release.Tag) != Version(tag) {
		return Release{}, "invalid"
	}
	return release, ""
}

func Architecture() string {
	if runtime.GOARCH == "arm" {
		return "armv7"
	}
	return runtime.GOARCH
}

// Official linux-ARCH binaries can require glibc. Alpine needs the musl archive.
func linuxSuffix() string {
	if runtime.GOOS == "linux" {
		if _, err := os.Stat("/etc/alpine-release"); err == nil {
			return "-musl"
		}
	}
	return ""
}
func (r Release) Digest(arch string) string {
	return r.assetDigest("sing-box-" + strings.TrimPrefix(r.Tag, "v") + "-linux-" + arch + linuxSuffix() + ".tar.gz")
}

func (r Release) assetDigest(name string) string {
	found := ""
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		value, ok := strings.CutPrefix(a.Digest, "sha256:")
		if !ok || !hashPattern.MatchString(value) || found != "" {
			return ""
		}
		found = strings.ToLower(value)
	}
	return found
}

// ResolveCore also accepts an explicitly pinned version and an independently
// supplied checksum for older archives that predate GitHub asset digests.
func (c Client) ResolveCore(ctx context.Context, requested, arch, checksum string) (string, string, error) {
	if requested == "" {
		requested = "latest"
	}
	switch arch {
	case "amd64", "arm64", "armv7", "386":
	default:
		return "", "", errors.New("unsupported Linux architecture")
	}
	if requested != "latest" && !stableTag(requested) {
		return "", "", errors.New("invalid sing-box version")
	}
	if checksum != "" {
		if !hashPattern.MatchString(checksum) {
			return "", "", errors.New("invalid sing-box checksum")
		}
		if requested != "latest" {
			return strings.TrimPrefix(requested, "v"), strings.ToLower(checksum), nil
		}
	}
	release, problem := c.lookup(ctx, Source{Repo: CoreRepo}, requested)
	// Installation alone can use a tested release if the latest tag cannot be
	// resolved. Never replace a requested exact version or an invalid digest.
	if problem == "limited" && requested == "latest" && checksum == "" {
		if alt, ok := bundledCore(); ok && alt.Digest(arch) != "" {
			fmt.Fprintln(os.Stderr, "GitHub API 限流，使用随面板验证过的 sing-box", alt.Tag)
			release, problem = alt, ""
		}
	}
	if problem != "" {
		return "", "", fmt.Errorf("sing-box release lookup failed (%s)", problem)
	}
	digest := release.Digest(arch)
	if digest == "" || checksum != "" && !strings.EqualFold(checksum, digest) {
		return "", "", errors.New("missing or mismatched sing-box archive checksum")
	}
	return strings.TrimPrefix(release.Tag, "v"), digest, nil
}
