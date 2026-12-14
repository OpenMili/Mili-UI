package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/model"
)

func TestBoundedLogHistory(t *testing.T) {
	m := &Manager{}
	for n := 0; n < edition.LogLimit+2; n++ {
		m.AppendLog("INFO", "test", fmt.Sprint(n))
	}
	logs := m.ListLogs()
	if len(logs) != edition.LogLimit || logs[0].Message != fmt.Sprint(edition.LogLimit+1) || logs[len(logs)-1].Message != "2" {
		t.Fatalf("unexpected %s history, length %d", edition.Name, len(logs))
	}
	m.ClearLogs()
	if len(m.ListLogs()) != 0 {
		t.Fatal("history not cleared")
	}
}

func TestStreamRuleBoundaries(t *testing.T) {
	for _, data := range []string{"", "abcd", "abcde", strings.Repeat("x", 100)} {
		var buf bytes.Buffer
		digest, err := streamRule(&buf, strings.NewReader(data), 4)
		if len(data) == 4 {
			if err != nil || digest != fmt.Sprintf("%x", sha256.Sum256([]byte(data))) || buf.String() != data {
				t.Fatal(digest, err)
			}
		} else if err == nil || digest != "" || buf.Len() > 5 {
			t.Fatalf("invalid size accepted %d", len(data))
		}
	}
}

func TestCompileLoadsOnlyReferencedRuleSets(t *testing.T) {
	p := CompileParams{
		RuleSets: []model.RuleSetItem{
			{Tag: "geosite-used", Enabled: true, LocalPath: "local.srs", Format: "binary"},
			{Tag: "geosite-other", Enabled: true, URL: "https://example.invalid/other.srs"},
		},
		Rules: []model.RoutingRule{
			{ID: "inactive", Tier: "global", MatchType: "geosite", MatchValues: []string{"other"}, OutboundTag: "block"},
			{ID: "active", Enabled: true, Tier: "global", MatchType: "geosite", MatchValues: []string{"used"}, OutboundTag: "block"},
		},
	}
	raw, err := CompileConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Route struct {
			Sets []struct{ Tag, Path string } `json:"rule_set"`
		}
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	sets := config.Route.Sets
	if len(sets) != 1 || sets[0].Tag != "geosite-used" || sets[0].Path != "local.srs" {
		t.Fatal(sets)
	}
}
