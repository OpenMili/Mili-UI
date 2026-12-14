package probe

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func DialLatencyMs(addr string, timeout time.Duration) (float64, bool) {
	if addr == "" || addr == "local" || addr == "0.0.0.0" {
		return 0, false
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return 0, false
	}
	_ = conn.Close()
	ms := float64(time.Since(start).Microseconds()) / 1000.0
	return float64(int(ms*10)) / 10, true
}

func ProbeHostUnlocks() []model.HostUnlock {
	targets := []struct {
		label string
		url   string
		check func(code int) bool
	}{
		{"Netflix", "https://www.netflix.com/title/70143836", func(c int) bool { return c == 200 }},
		{"Disney+", "https://www.disneyplus.com/", func(c int) bool { return c == 200 || c == 301 || c == 302 }},
		{"ChatGPT", "https://chatgpt.com/cdn-cgi/trace", func(c int) bool { return c == 200 }},
		{"TikTok", "https://www.tiktok.com/api/v1/item_list/", func(c int) bool { return c == 200 || c == 301 || c == 302 }},
	}

	client := &http.Client{
		Timeout: 3000 * time.Millisecond,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res := make([]model.HostUnlock, len(targets))
	var wg sync.WaitGroup
	for i, tgt := range targets {
		wg.Add(1)
		go func(idx int, label, targetURL string, check func(int) bool) {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodGet, targetURL, nil)
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0.0.0 Safari/537.36")
			resp, err := client.Do(req)
			ok := err == nil && check(resp.StatusCode)
			if resp != nil {
				_ = resp.Body.Close()
			}
			res[idx] = model.HostUnlock{Label: label, OK: ok}
		}(i, tgt.label, tgt.url, tgt.check)
	}
	wg.Wait()
	return res
}
