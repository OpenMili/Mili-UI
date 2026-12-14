package providers

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

const (
	CatalogPath = "/v1/openmili/catalog"
	OrdersPath  = "/v1/openmili/orders"
	ProxiesPath = "/v1/openmili/proxies"
	UsagePath   = "/v1/openmili/usage"
	RotatePath  = "/v1/openmili/rotate"
)

var ErrNotConfigured = errors.New("provider integration is not configured")

var providerHTTP = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type Client struct{ BaseURL, PartnerID, Secret string }

type OrderRequest struct {
	SkuID        string `json:"sku_id"`
	Quantity     int    `json:"quantity"`
	RenewOrderID string `json:"renew_order_id,omitempty"`
}

type OrderResponse struct {
	ID          string `json:"order_id"`
	CheckoutURL string `json:"checkout_url"`
}

type Allocation struct {
	ID             string   `json:"id"`
	Host           string   `json:"host"`
	Port           int      `json:"port"`
	Protocol       string   `json:"protocol"`
	Username       string   `json:"username"`
	Password       string   `json:"password"`
	PrivateKey     string   `json:"private_key"`
	PeerPublicKey  string   `json:"peer_public_key"`
	LocalAddresses []string `json:"local_addresses"`
	ExitIP         string   `json:"exit_ip"`
	ExpiresAt      string   `json:"expires_at"`
	UsedGB         float64  `json:"used_gb"`
	QuotaGB        float64  `json:"quota_gb"`
}

func endpoint(raw string, allowLoopback bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("invalid provider URL")
	}
	if u.Scheme == "https" {
		return u, nil
	}
	if u.Scheme == "http" && allowLoopback {
		addr, err := netip.ParseAddr(u.Hostname())
		if err == nil && addr.IsLoopback() || strings.EqualFold(u.Hostname(), "localhost") {
			return u, nil
		}
	}
	return nil, errors.New("provider URL requires HTTPS")
}

func ValidCheckoutURL(raw string) bool {
	_, err := endpoint(raw, true)
	return err == nil
}

func (c Client) Configured() bool {
	return c.BaseURL != "" && c.PartnerID != "" && WebhookSecretConfigured(c.Secret)
}

func SetSignature(req *http.Request, partnerID, secret string, body []byte) {
	timestamp := time.Now().Unix()
	req.Header.Set("X-OpenMili-Partner-Id", partnerID)
	req.Header.Set("X-OpenMili-Timestamp", fmt.Sprint(timestamp))
	req.Header.Set("X-OpenMili-Signature", SignRequest(secret, timestamp, req.Method, req.URL.RequestURI(), string(body)))
}

func VerifyRequest(req *http.Request, partnerID, secret string, body []byte) bool {
	actualID := req.Header.Get("X-OpenMili-Partner-Id")
	return (actualID == partnerID || (req.Method == http.MethodPost && actualID == "" && strings.Contains(req.URL.Path, "/webhooks"))) &&
		VerifyWebhookSignature(secret, req.Header.Get("X-OpenMili-Timestamp"), req.Header.Get("X-OpenMili-Signature"), req.Method, req.URL.RequestURI(), string(body), time.Now())
}

// Exchange forwards a fixed provider API endpoint using the configured credentials.
func (c Client) Exchange(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, int, error) {
	if !c.Configured() {
		return nil, 0, ErrNotConfigured
	}
	u, err := endpoint(c.BaseURL, true)
	if err != nil || u.RawQuery != "" || u.RawPath != "" {
		return nil, 0, errors.New("invalid provider API base URL")
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	u.RawQuery = query.Encode()
	return signedExchange(ctx, method, u, c.PartnerID, c.Secret, body)
}

func signedExchange(ctx context.Context, method string, u *url.URL, partnerID, secret string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, 0, errors.New("could not prepare provider request")
	}
	SetSignature(req, partnerID, secret, body)
	req.Header.Set("Accept", "application/json")
	if len(body) != 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := providerHTTP.Do(req)
	if err != nil {
		return nil, 0, errors.New("provider connection failed")
	}
	defer resp.Body.Close()
	const limit = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil, 0, errors.New("invalid provider response size")
	}
	return raw, resp.StatusCode, nil
}

func (c Client) JSON(ctx context.Context, method, path string, query url.Values, request, out any) error {
	var body []byte
	if request != nil {
		var err error
		body, err = json.Marshal(request)
		if err != nil {
			return err
		}
	}
	raw, status, err := c.Exchange(ctx, method, path, query, body)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("provider returned HTTP %d", status)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("invalid provider response")
	}
	return nil
}

func (c Client) Catalog(ctx context.Context) ([]model.ResidentialOffer, error) {
	var resp struct{ Offers []model.ResidentialOffer }
	if err := c.JSON(ctx, http.MethodGet, CatalogPath, nil, nil, &resp); err != nil {
		return nil, err
	}
	return append([]model.ResidentialOffer{}, resp.Offers...), nil
}

func (c Client) CreateOrder(ctx context.Context, order OrderRequest) (OrderResponse, error) {
	var output OrderResponse
	if err := c.JSON(ctx, http.MethodPost, OrdersPath, nil, order, &output); err != nil {
		return output, err
	}
	if strings.TrimSpace(output.ID) == "" || len(output.ID) > 200 || !ValidCheckoutURL(output.CheckoutURL) {
		return output, errors.New("provider returned an invalid checkout")
	}
	return output, nil
}

func (c Client) Allocations(ctx context.Context, orderID string) ([]Allocation, error) {
	var resp struct{ Proxies []Allocation }
	if err := c.JSON(ctx, http.MethodGet, ProxiesPath, url.Values{"order_id": {orderID}}, nil, &resp); err != nil {
		return nil, err
	}
	if len(resp.Proxies) == 0 || len(resp.Proxies) > 1000 {
		return nil, errors.New("provider did not return usable allocations")
	}
	seen := make(map[string]bool, len(resp.Proxies))
	for i, allocation := range resp.Proxies {
		if !allocation.valid() || seen[allocation.ID] {
			return nil, fmt.Errorf("invalid provider allocation at position %d", i+1)
		}
		seen[allocation.ID] = true
	}
	return resp.Proxies, nil
}

func (a Allocation) valid() bool {
	if a.ID == "" || len(a.ID) > 200 || a.Port < 1 || a.Port > 65535 || strings.TrimSpace(a.Host) == "" || strings.ContainsAny(a.Host, "/?#@ []\t\r\n") {
		return false
	}
	if a.Protocol == "socks5" || a.Protocol == "http" {
		return true
	}
	if a.Protocol != "wireguard" || len(a.LocalAddresses) == 0 || len(a.PrivateKey) != 44 || len(a.PeerPublicKey) != 44 {
		return false
	}
	return validWireGuardAllocation(a)
}

func ForwardWebhook(ctx context.Context, target, partnerID, secret string, body []byte) error {
	u, err := endpoint(target, true)
	if err != nil {
		return err
	}
	_, status, err := signedExchange(ctx, http.MethodPost, u, partnerID, secret, body)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("panel webhook returned HTTP %d", status)
	}
	return nil
}

func hashID(prefix string, parts ...string) string {
	hash := sha256Parts(parts)
	return prefix + hex.EncodeToString(hash[:16])
}
