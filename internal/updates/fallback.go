package updates

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

// CI embeds the eight archive digests from the very same official release used
// to build and test the images. No URLs are taken from this metadata.
var coreManifest string

func bundledCore() (Release, bool) {
	var r Release
	if json.Unmarshal([]byte(coreManifest), &r) != nil || !r.stable() || len(r.Assets) != 8 {
		return Release{}, false
	}
	return r, true
}

// The public latest-release redirect remains readable when a shared IP hits
// GitHub's API rate limit. Do not follow the redirect or trust another host.
func (c Client) publicLatest(ctx context.Context, repo string) (Release, bool) {
	base := "https://github.com/" + repo + "/releases/"
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, base+"latest", nil)
	if err != nil {
		return Release{}, false
	}
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, false
	}
	defer resp.Body.Close()
	tag, ok := strings.CutPrefix(resp.Header.Get("Location"), base+"tag/")
	if resp.StatusCode != http.StatusFound || !ok || !stableTag(tag) {
		return Release{}, false
	}
	if repo == CoreRepo {
		r, ok := bundledCore()
		if !ok || r.Tag != tag || r.Digest(Architecture()) == "" {
			return Release{}, false
		}
		return r, true
	}
	return Release{Tag: tag}, true
}
