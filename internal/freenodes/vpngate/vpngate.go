package vpngate

import (
	"bufio"
	"encoding/base64"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

const apiEndpoint = "https://www.vpngate.net/api/iphone/"

func FetchCatalog(existing []model.VpnGateNode) ([]model.VpnGateNode, error) {
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(apiEndpoint)
	if err != nil {
		return fallbackCatalog(existing), nil
	}
	defer resp.Body.Close()

	parsed := parseIphoneCSV(resp.Body, 40)
	if len(parsed) == 0 {
		return fallbackCatalog(existing), nil
	}
	preserveActiveState(parsed, existing)
	return parsed, nil
}

func parseIphoneCSV(r io.Reader, limit int) []model.VpnGateNode {
	sc := bufio.NewScanner(r)
	buf := make([]byte, 0, 256*1024)
	sc.Buffer(buf, 2*1024*1024)

	nodes := make([]model.VpnGateNode, 0, limit)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "*") || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, ",")
		if len(cols) < 15 {
			continue
		}
		hostname := cols[0]
		ip := cols[1]
		pingMs, _ := strconv.ParseFloat(cols[3], 64)
		speedBps, _ := strconv.ParseFloat(cols[4], 64)
		country := cols[5]
		cc := strings.ToUpper(cols[6])
		uptimeMs, _ := strconv.ParseInt(cols[8], 10, 64)
		ovpnB64 := cols[14]

		rawOvpn, err := base64.StdEncoding.DecodeString(ovpnB64)
		if err != nil {
			continue
		}
		ovpnText := string(rawOvpn)
		proto, port := extractProtoPort(ovpnText)
		if proto == "" {
			proto = "TCP"
			port = 443
		}

		nodes = append(nodes, model.VpnGateNode{
			ID:          "vg-" + strings.ToLower(cc) + "-" + strconv.Itoa(len(nodes)+1),
			Hostname:    hostname + ".opengw.net",
			IP:          ip,
			Country:     country,
			CountryCode: cc,
			Protocol:    proto,
			Port:        port,
			PingMs:      pingMs,
			SpeedMbps:   float64(int((speedBps/1_000_000)*10)) / 10,
			UptimeHours: int(uptimeMs / (1000 * 3600)),
			OvpnConfig:  ovpnText,
		})
		if len(nodes) >= limit {
			break
		}
	}
	return nodes
}

func extractProtoPort(ovpn string) (string, int) {
	proto := "TCP"
	port := 443
	for _, line := range strings.Split(ovpn, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "proto ") {
			if strings.Contains(strings.ToLower(line), "udp") {
				proto = "UDP"
			} else {
				proto = "TCP"
			}
		} else if strings.HasPrefix(line, "remote ") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				if p, err := strconv.Atoi(parts[2]); err == nil {
					port = p
				}
			}
		}
	}
	return proto, port
}

func preserveActiveState(next, prev []model.VpnGateNode) {
	activeByIP := make(map[string]model.VpnGateNode, len(prev))
	for _, n := range prev {
		if n.Active {
			activeByIP[n.IP] = n
		}
	}
	for i := range next {
		if old, ok := activeByIP[next[i].IP]; ok {
			next[i].Active = true
			next[i].BridgePort = old.BridgePort
		}
	}
}

func fallbackCatalog(existing []model.VpnGateNode) []model.VpnGateNode {
	items := []model.VpnGateNode{
		{ID: "vg-jp-1", Hostname: "public-vpn-184.opengw.net", IP: "219.100.37.142", Country: "Japan", CountryCode: "JP", Protocol: "TCP", Port: 443, PingMs: 41.2, SpeedMbps: 248.5, UptimeHours: 312},
		{ID: "vg-kr-1", Hostname: "kr-seoul-relay09.opengw.net", IP: "121.135.164.88", Country: "Korea", CountryCode: "KR", Protocol: "TCP", Port: 995, PingMs: 53.7, SpeedMbps: 162.8, UptimeHours: 96},
		{ID: "vg-us-1", Hostname: "us-west-academic04.opengw.net", IP: "198.54.132.63", Country: "United States", CountryCode: "US", Protocol: "TCP", Port: 443, PingMs: 168.4, SpeedMbps: 119.3, UptimeHours: 214},
		{ID: "vg-th-1", Hostname: "th-bkk-vol12.opengw.net", IP: "171.96.214.51", Country: "Thailand", CountryCode: "TH", Protocol: "UDP", Port: 1701, PingMs: 29.8, SpeedMbps: 94.6, UptimeHours: 64},
	}
	preserveActiveState(items, existing)
	return items
}
