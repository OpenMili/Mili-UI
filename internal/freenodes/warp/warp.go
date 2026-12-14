package warp

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func Register(cfg model.WarpConfig) (model.WarpConfig, error) {
	if cfg.PrivateKey == "" {
		priv, pub, err := generateWireGuardKeys()
		if err != nil {
			return cfg, err
		}
		{
			cfg.PrivateKey = priv
			cfg.AssignedIPv4, cfg.AssignedIPv6 = "", ""
			client := &http.Client{Timeout: 5 * time.Second}
			body, _ := json.Marshal(map[string]any{
				"key":        pub,
				"install_id": "",
				"tos":        time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
				"model":      "OpenMili-Linux",
				"type":       "Android",
				"locale":     "en_US",
			})
			req, _ := http.NewRequest(http.MethodPost, "https://api.cloudflareclient.com/v0a2158/reg", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("CF-Client-Version", "a-6.11-2223")
			if resp, reqErr := client.Do(req); reqErr == nil {
				var reg struct {
					Config struct {
						ClientID  string `json:"client_id"`
						Interface struct {
							Addresses struct {
								V4 string `json:"v4"`
								V6 string `json:"v6"`
							} `json:"addresses"`
						} `json:"interface"`
					} `json:"config"`
				}
				if resp.StatusCode/100 == 2 && json.NewDecoder(resp.Body).Decode(&reg) == nil && net.ParseIP(reg.Config.Interface.Addresses.V4).To4() != nil {
					cfg.AssignedIPv4 = reg.Config.Interface.Addresses.V4
					cfg.AssignedIPv6 = reg.Config.Interface.Addresses.V6
				}
				_ = resp.Body.Close()
			}
		}
	}
	if cfg.Endpoint == "" {
		if cfg.EndpointStack == "ipv6" {
			cfg.Endpoint = "[2606:4700:d0::a29f:c10a]:2408"
		} else {
			cfg.Endpoint = "162.159.193.10:2408"
		}
	}
	if cfg.AssignedIPv4 == "" || net.ParseIP(cfg.AssignedIPv6) == nil {
		return model.WarpConfig{}, errors.New("WARP registration failed or returned invalid addresses")
	}
	if cfg.ExitRegion == "" {
		cfg.ExitRegion = "Cloudflare WARP"
	}
	return cfg, nil
}

func generateWireGuardKeys() (privB64, pubB64 string, err error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("wireguard keygen: %w", err)
	}
	return base64.StdEncoding.EncodeToString(priv.Bytes()), base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes()), nil
}
