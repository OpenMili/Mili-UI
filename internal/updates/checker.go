package updates

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Interval = 6 * time.Hour
const retryDelay = time.Hour
const refreshLimit = time.Minute

type Component struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	State     string `json:"state"`
	Problem   string `json:"problem,omitempty"`
	CheckedAt string `json:"checkedAt,omitempty"`
	Digest    string `json:"-"`
	Tag       string `json:"-"`
	files     []Download
}
type Report struct {
	Panel      Component `json:"panel"`
	Core       Component `json:"core"`
	CheckedAt  string    `json:"checkedAt,omitempty"`
	Checking   bool      `json:"checking"`
	Repository string    `json:"repository,omitempty"`
}

type Checker struct {
	client   Client
	source   Source
	current  string
	core     func() (string, bool)
	mu       sync.Mutex
	report   Report
	next     [2]time.Time
	manual   time.Time
	inFlight chan struct{}
	cache    string
	changed  chan struct{}
	catalog  catalogCache
	pinned   downloadCache
}

func New(source Source, current string, core func() (string, bool), dataDir string) *Checker {
	c := &Checker{client: NewClient(), source: source, current: current, core: core, changed: make(chan struct{}, 1)}
	if source.Base == "" && repoPattern.MatchString(source.Repo) {
		c.report.Repository = source.Repo
	}
	if dataDir != "" {
		c.cache = filepath.Join(dataDir, "update-status.json")
	}
	return c
}

func classify(item Component, version string, installed bool) Component {
	item.Current = version
	switch {
	case item.Problem != "":
		item.State = "error"
	case item.Latest == "":
		item.State = "checking"
	case !installed:
		item.State = "missing"
	default:
		item.State = Compare(version, item.Latest)
	}
	return item
}
func (c *Checker) describe(report Report) Report {
	version, installed := c.core()
	report.Core = classify(report.Core, version, installed)
	report.Panel = classify(report.Panel, c.current, true)
	return report
}
func (c *Checker) Snapshot() Report {
	c.mu.Lock()
	report := c.report
	report.Checking = c.inFlight != nil
	c.mu.Unlock()
	return c.describe(report)
}

// Cache is only for printing a menu without waiting for the network. Never use
// an on-disk result to select a binary or establish an integrity digest.
func (c *Checker) Cached() (Report, bool) {
	var r Report
	raw, err := os.ReadFile(c.cache)
	c.mu.Lock()
	repo := c.report.Repository
	c.mu.Unlock()
	if err != nil || json.Unmarshal(raw, &r) != nil || r.Repository != repo {
		return r, false
	}
	ts, err := time.Parse(time.RFC3339, r.CheckedAt)
	age := time.Since(ts)
	if err != nil || age < 0 || age > Interval+time.Minute {
		return r, false
	}
	return c.describe(r), true
}
func (c *Checker) save(r Report) {
	if c.cache == "" {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(c.cache), ".updates-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(r)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), c.cache)
	}
}

// Check joins concurrent refreshes and allows retries for failed sources without
// repeatedly polling healthy sources. Force applies to authenticated manual checks.
func (c *Checker) Check(ctx context.Context, force bool) Report {
	c.mu.Lock()
	if wait := c.inFlight; wait != nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-wait:
		}
		return c.Snapshot()
	}
	now := time.Now()
	force = force && !now.Before(c.manual)
	due := [2]bool{force || !now.Before(c.next[0]), force || !now.Before(c.next[1])}
	if !due[0] && !due[1] {
		c.mu.Unlock()
		return c.Snapshot()
	}
	if force {
		c.manual = now.Add(refreshLimit)
	}
	done := make(chan struct{})
	c.inFlight = done
	report := c.report
	c.mu.Unlock()
	var wg sync.WaitGroup
	results := [2]*Component{&report.Panel, &report.Core}
	sources := [2]Source{c.source, {Repo: CoreRepo}}
	for i, source := range sources {
		if !due[i] {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, problem := c.client.lookup(ctx, source, "latest")
			item := results[i]
			item.Problem = problem
			if problem != "" {
				item.Tag, item.Digest, item.files = "", "", nil
				return
			}
			item.Tag = release.Tag
			item.files = release.downloads(source, i == 1)
			item.Latest = Version(release.Tag)
			item.CheckedAt = time.Now().UTC().Format(time.RFC3339)
			if i == 1 {
				item.Digest = release.Digest(Architecture())
			}
		}()
	}
	wg.Wait()
	c.mu.Lock()
	if ctx.Err() == nil {
		now = time.Now()
		report.CheckedAt = now.UTC().Format(time.RFC3339)
		for i, item := range results {
			if due[i] {
				interval := Interval
				if item.Problem != "" {
					interval = retryDelay
				}
				c.next[i] = now.Add(interval)
			}
		}
		c.report = report
	}
	c.mu.Unlock()
	if ctx.Err() == nil {
		c.save(report)
	}
	c.mu.Lock()
	close(done)
	c.inFlight = nil
	if force {
		select {
		case c.changed <- struct{}{}:
		default:
		}
	}
	c.mu.Unlock()
	return c.Snapshot()
}
func (c *Checker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		c.Check(ctx, false)
		c.mu.Lock()
		next := c.next[0]
		if c.next[1].Before(next) {
			next = c.next[1]
		}
		c.mu.Unlock()
		if ctx.Err() != nil {
			return
		}
		timer := time.NewTimer(max(time.Second, time.Until(next)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-c.changed:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// The console only consumes single-line, validated version identifiers.
func DisplayVersion(value string) string {
	if Version(value) != "" {
		return strings.TrimSpace(value)
	}
	if value == "dev" || strings.HasPrefix(value, "dev-") {
		return "dev"
	}
	return "unknown"
}
