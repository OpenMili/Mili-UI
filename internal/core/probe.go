package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/edition"
	"github.com/openmili/openmili-vpn/internal/model"
)

// Only query the authenticated local runtime using an existing tag. The probe destination is fixed.
func (m *Manager) ProbeDelay(ctx context.Context, tag string) (float64, error) {
	m.mu.RLock()
	ok := m.running && m.applyStatus == "applied" && m.clashToken != ""
	m.mu.RUnlock()
	if !ok {
		return 0, errors.New("sing-box is not running with the current configuration")
	}
	if tag == "" || tag == "block" || strings.ContainsAny(tag, "/\\") || tag == "." || tag == ".." {
		return 0, errors.New("invalid probe target")
	}
	req, err := m.clashRequest(ctx, "GET", "/proxies/"+url.PathEscape(tag)+"/delay?timeout=5000&url="+url.QueryEscape("https://www.gstatic.com/generate_204"))
	if err != nil {
		return 0, err
	}
	c := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	var result struct{ Delay float64 }
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&result) != nil || result.Delay <= 0 {
		return 0, errors.New("outbound HTTPS request failed")
	}
	return result.Delay, nil
}
func (m *Manager) ProbeOutbounds(ctx context.Context, items []model.OutboundItem) ([]model.OutboundItem, error) {
	m.mu.RLock()
	ready := m.running && m.applyStatus == "applied"
	m.mu.RUnlock()
	if !ready {
		return nil, errors.New("sing-box is not running with the current configuration")
	}
	var wait sync.WaitGroup
	slots := make(chan struct{}, edition.ProbeParallelism)
	for i := range items {
		if items[i].Kind == "block" {
			continue
		}
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wait.Wait()
			return nil, ctx.Err()
		}
		wait.Add(1)
		go func() {
			defer wait.Done()
			defer func() { <-slots }()
			item := &items[i]
			delay, e := m.ProbeDelay(ctx, item.Tag)
			item.ProbedAt = time.Now().UTC().Format(time.RFC3339)
			item.LatencyMs = nil
			item.Status = "offline"
			if e == nil {
				item.LatencyMs = &delay
				item.Status = "online"
				if delay > 300 {
					item.Status = "degraded"
				}
			}
		}()
	}
	wait.Wait()
	return items, ctx.Err()
}
