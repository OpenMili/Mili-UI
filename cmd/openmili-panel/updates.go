package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/updates"
)

// These commands also work in an installer staging directory, before a database exists.
func runVersionCommand(cfg config.Config) (bool, error) {
	if cfg.CompareRelease != "" {
		current, next, ok := strings.Cut(cfg.CompareRelease, ",")
		if !ok {
			return true, fmt.Errorf("expected installed,candidate versions")
		}
		fmt.Println(updates.Compare(current, next))
		return true, nil
	}
	if cfg.ListSingBox {
		result := updates.NewClient().CoreVersions(context.Background(), updates.Architecture())
		if len(result.Versions) == 0 {
			return true, fmt.Errorf("sing-box releases: %s", result.Problem)
		}
		for _, v := range result.Versions {
			fmt.Println(v)
		}
		return true, nil
	}
	if cfg.ResolveSingBox != "" {
		version, digest, err := updates.NewClient().ResolveCore(context.Background(), cfg.ResolveSingBox, updates.Architecture(), os.Getenv("OPENMILI_SINGBOX_SHA256"))
		if err != nil {
			return true, err
		}
		fmt.Printf("%s %s\n", version, digest)
		return true, nil
	}
	if !cfg.CheckUpdates && !cfg.CachedUpdates {
		return false, nil
	}
	source := updates.PanelSource(cfg.ConfigFile, cfg.UpdateRepo, cfg.ReleaseBase)
	checker := updates.New(source, config.Version, func() (string, bool) { return core.DetectVersion(cfg.SingBoxBin) }, cfg.DataDir)
	var report updates.Report
	if cfg.CachedUpdates {
		r, ok := checker.Cached()
		if !ok {
			return true, nil
		}
		report = r
	} else {
		report = checker.Check(context.Background(), true)
	}
	fmt.Printf("PANEL_EDITION=%s\n", edition.Name)
	for _, part := range []struct {
		key       string
		component updates.Component
	}{{"PANEL", report.Panel}, {"CORE", report.Core}} {
		c := part.component
		fmt.Printf("%s_CURRENT=%s\n%s_LATEST=%s\n%s_STATE=%s\n%s_PROBLEM=%s\n", part.key, updates.DisplayVersion(c.Current), part.key, updates.DisplayVersion(c.Latest), part.key, c.State, part.key, c.Problem)
	}
	if !cfg.CachedUpdates {
		fmt.Printf("PANEL_TAG=%s\nCORE_SHA256=%s\n", report.Panel.Tag, report.Core.Digest)
		// Return the exact release directory that was checked, not a second moving latest URL.
		if report.Panel.Problem == "" && report.Panel.Tag != "" {
			base := source.Base
			if base == "" {
				base = "https://github.com/" + source.Repo + "/releases/download/" + report.Panel.Tag
			}
			fmt.Printf("PANEL_BASE=%s\n", base)
		}
	}
	return true, nil
}
