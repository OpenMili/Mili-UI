package certs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Always remove only the TXT record created by this order. No credentials are logged or stored in panel data.
func cloudflarePublisher(ctx context.Context, host, token string) challengePublisher {
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(ctx context.Context, method, path string, body []byte, dst any) error {
		req, err := http.NewRequestWithContext(ctx, method, "https://api.cloudflare.com/client/v4/"+path, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var reply struct {
			Success bool
			Result  json.RawMessage
		}
		if resp.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply) != nil || !reply.Success {
			return fmt.Errorf("Cloudflare DNS API failed (HTTP %d)", resp.StatusCode)
		}
		if dst != nil {
			return json.Unmarshal(reply.Result, dst)
		}
		return nil
	}
	return func(_, value string) (func(), error) {
		zone := ""
		for candidate := host; strings.Contains(candidate, "."); candidate = candidate[strings.IndexByte(candidate, '.')+1:] {
			var zones []struct{ ID, Name string }
			if e := request(ctx, "GET", "zones?name="+url.QueryEscape(candidate), nil, &zones); e != nil {
				return nil, e
			}
			if len(zones) > 0 && zones[0].Name == candidate {
				zone = zones[0].ID
				break
			}
		}
		if zone == "" {
			return nil, errors.New("Cloudflare zone not found or missing Zone Read permission")
		}
		name := "_acme-challenge." + host
		path := "zones/" + url.PathEscape(zone) + "/dns_records"
		body, _ := json.Marshal(map[string]any{"name": name, "type": "TXT", "content": value, "ttl": 60})
		var record struct{ ID string }
		if e := request(ctx, "POST", path, body, &record); e != nil {
			return nil, e
		}
		if record.ID == "" {
			return nil, errors.New("missing DNS record ID")
		}
		cleanup := func() {
			c, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			_ = request(c, "DELETE", path+"/"+url.PathEscape(record.ID), nil, nil)
		}
		wait, stop := context.WithTimeout(ctx, 2*time.Minute)
		defer stop()
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			rr, _ := net.DefaultResolver.LookupTXT(wait, name)
			for _, txt := range rr {
				if txt == value {
					return cleanup, nil
				}
			}
			select {
			case <-wait.Done():
				cleanup()
				return nil, errors.New("DNS TXT propagation timed out")
			case <-ticker.C:
			}
		}
	}
}
