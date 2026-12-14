package updates

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

func stableTag(tag string) bool {
	return len(tag) <= 80 && tagPattern.MatchString(tag) && Version(tag) != ""
}
func (r Release) stable() bool { return !r.Draft && !r.Prerelease && stableTag(r.Tag) }

// Empty settings from previous versions follow the latest stable release.
// Never interpret the legacy coreVersionPinned display field as a user choice.
func CoreTarget(value string) (string, bool) {
	switch value {
	case "", "latest":
		return "latest", true
	case "keep":
		return "keep", true
	}
	if !stableTag(value) {
		return "", false
	}
	return strings.TrimPrefix(value, "v"), true
}

type CoreCatalog struct {
	Versions []string `json:"versions"`
	Arch     string   `json:"arch"`
	Problem  string   `json:"problem,omitempty"`
}

type catalogCache struct {
	mu       sync.Mutex
	report   CoreCatalog
	expires  time.Time
	inFlight chan struct{}
}

// Fetch only on demand. A page with many prereleases can include thousands of
// assets, so use a bounded response and never follow links from the payload.
func (c Client) CoreVersions(ctx context.Context, arch string) CoreCatalog {
	result := CoreCatalog{Arch: arch, Versions: []string{}}
	seen := map[string]bool{}
	for _, page := range []string{"1", "2"} {
		raw, problem := c.fetch(ctx, githubAPI+CoreRepo+"/releases?per_page=20&page="+page, true, 16<<20)
		if problem != "" {
			result.Problem = problem
			break
		}
		var items []Release
		if json.Unmarshal(raw, &items) != nil || items == nil || len(items) > 20 {
			result.Problem = "invalid"
			break
		}
		for _, r := range items {
			if !r.stable() || r.Digest(arch) == "" {
				continue
			}
			tag := Version(r.Tag)
			if !seen[tag] {
				result.Versions = append(result.Versions, tag)
				seen[tag] = true
			}
		}
		if len(items) < 20 || len(result.Versions) >= 8 {
			break
		}
	}
	slices.SortFunc(result.Versions, func(a, b string) int { return semver.Compare(b, a) })
	if len(result.Versions) > 12 {
		result.Versions = result.Versions[:12]
	}
	if result.Problem == "" && len(result.Versions) == 0 {
		result.Problem = "unpublished"
	}
	return result
}

// Keep this list separate from the six-hour latest-version report. A cached
// choice is never an archive URL or an integrity check for an installation.
func (c *Checker) CoreVersions(ctx context.Context) CoreCatalog {
	cache := &c.catalog
	// Share a single download. Entering an exact version should not have to
	// wait for the (much larger) catalog request to complete.
	for {
		cache.mu.Lock()
		if time.Now().Before(cache.expires) {
			result := cache.report
			cache.mu.Unlock()
			return result
		}
		if done := cache.inFlight; done != nil {
			cache.mu.Unlock()
			select {
			case <-ctx.Done():
				return CoreCatalog{Arch: Architecture(), Versions: []string{}, Problem: "network"}
			case <-done:
				continue
			}
		}
		cache.inFlight = make(chan struct{})
		cache.mu.Unlock()
		break
	}
	result := c.client.CoreVersions(ctx, Architecture())
	cache.mu.Lock()
	defer func() { close(cache.inFlight); cache.inFlight = nil; cache.mu.Unlock() }()
	if ctx.Err() != nil {
		return result
	}
	ttl := 30 * time.Minute
	if result.Problem != "" {
		ttl = 0
		if result.Problem == "limited" {
			ttl = time.Minute
		}
		if len(result.Versions) == 0 && len(cache.report.Versions) > 0 {
			result.Versions = cache.report.Versions
		}
	}
	cache.report = result
	cache.expires = time.Now().Add(ttl)
	return result
}

// A manually entered release may be older than the catalog. Verify its exact
// tag and the server's Linux archive before persisting the preference.
func (c *Checker) VerifyTarget(ctx context.Context, target string) string {
	value, ok := CoreTarget(target)
	if !ok {
		return "invalid"
	}
	if value == "latest" || value == "keep" {
		return ""
	}
	c.catalog.mu.Lock()
	found := time.Now().Before(c.catalog.expires) && c.catalog.report.Problem == "" && slices.Contains(c.catalog.report.Versions, "v"+value)
	c.catalog.mu.Unlock()
	if found {
		return ""
	}
	r, problem := c.client.lookup(ctx, Source{Repo: CoreRepo}, value)
	if problem != "" {
		return problem
	}
	if r.Digest(Architecture()) == "" {
		return "unpublished"
	}
	return ""
}
