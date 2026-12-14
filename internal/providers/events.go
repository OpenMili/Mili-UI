package providers

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
)

func ParseEvent(body []byte, partnerID string) (model.PartnerWebhookEvent, error) {
	var payload struct {
		model.PartnerWebhookEvent
		EventID    string   `json:"event_id"`
		Partner    string   `json:"partner_id"`
		Provider   string   `json:"provider_name"`
		Order      string   `json:"order_id"`
		SKU        string   `json:"sku_id"`
		Gross      *float64 `json:"gross_amount_usd"`
		Rate       *float64 `json:"commission_rate"`
		Commission *float64 `json:"commission_usd"`
		Time       string   `json:"occurred_at"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return model.PartnerWebhookEvent{}, errors.New("invalid webhook JSON")
	}
	ev := payload.PartnerWebhookEvent
	if payload.Partner != "" {
		ev.PartnerID = payload.Partner
	}
	if ev.PartnerID != "" && ev.PartnerID != partnerID {
		return ev, errors.New("webhook partner does not match")
	}
	if payload.Provider != "" {
		ev.ProviderName = payload.Provider
	}
	if payload.Order != "" {
		ev.OrderID = payload.Order
	}
	if payload.SKU != "" {
		ev.SkuID = payload.SKU
	}
	if payload.Gross != nil {
		ev.GrossAmountUSD = *payload.Gross
	}
	if payload.Rate != nil {
		ev.CommissionRate = *payload.Rate
	}
	if payload.Commission != nil {
		ev.CommissionUSD = *payload.Commission
	}
	if payload.Time != "" {
		ev.OccurredAt = payload.Time
	}
	if payload.EventID != "" {
		ev.ID = payload.EventID
	}
	if len(ev.ID) > 200 || strings.TrimSpace(ev.OrderID) == "" || strings.TrimSpace(ev.SkuID) == "" || len(ev.OrderID) > 200 || len(ev.SkuID) > 200 {
		return ev, errors.New("event requires an order and a SKU")
	}
	switch ev.Event {
	case "order.paid", "order.renewed", "order.refunded", "usage.settled":
	default:
		return ev, errors.New("unsupported provider event")
	}
	if ev.CommissionRate < 0 || ev.CommissionRate > 1 || (!ev.IsRefund() && (ev.GrossAmountUSD < 0 || ev.CommissionUSD < 0)) {
		return ev, errors.New("invalid settlement amounts")
	}
	timestamp, err := time.Parse(time.RFC3339Nano, ev.OccurredAt)
	if err != nil {
		timestamp, err = time.Parse("2006-01-02 15:04", ev.OccurredAt)
		if err != nil {
			return ev, errors.New("invalid event timestamp")
		}
	}
	ev.OccurredAt = timestamp.UTC().Format("2006-01-02T15:04:05.000000000Z")
	ev.PartnerID, ev.SignatureValid = partnerID, true
	if ev.ID == "" {
		ev.ID = hashID("event-", partnerID, ev.OrderID, ev.SkuID, ev.Event, ev.OccurredAt,
			strconv.FormatFloat(ev.GrossAmountUSD, 'g', -1, 64), strconv.FormatFloat(ev.CommissionUSD, 'g', -1, 64))
	} else {
		ev.ID = hashID("event-", partnerID, ev.ID)
	}
	return ev, nil
}

func sha256Parts(parts []string) [32]byte {
	return sha256.Sum256([]byte(strings.Join(parts, "\x00")))
}

func validWireGuardAllocation(a Allocation) bool {
	for _, key := range []string{a.PrivateKey, a.PeerPublicKey} {
		raw, err := base64.StdEncoding.DecodeString(key)
		if err != nil || len(raw) != 32 {
			return false
		}
	}
	for _, addr := range a.LocalAddresses {
		if _, err := netip.ParsePrefix(addr); err != nil {
			return false
		}
	}
	return true
}

func ProvisionAllocation(order model.ProviderOrder, a Allocation) (model.ProvisionedResidentialProxy, model.OutboundItem) {
	offer := order.Offer
	id := hashID("res-", order.ID, a.ID)
	proxy := model.ProvisionedResidentialProxy{
		ID: id, OrderID: order.ID, ProviderAllocationID: a.ID, ProviderName: offer.ProviderName,
		Country: offer.Country, CountryCode: offer.CountryCode, City: offer.City, IpType: offer.IpType,
		ExitIP: a.ExitIP, Protocol: a.Protocol, OutboundTag: id, PurityScore: offer.PurityScore,
		UsedGB: a.UsedGB, QuotaGB: a.QuotaGB, ExpiresAt: a.ExpiresAt, Status: "active",
	}
	outbound := model.OutboundItem{
		ID: id, Tag: id, Name: offer.ProviderName + " · " + offer.City, Kind: a.Protocol,
		Server: net.JoinHostPort(a.Host, strconv.Itoa(a.Port)), Region: offer.City, CountryCode: offer.CountryCode,
		Status: "online", Source: "marketplace", ProviderOrderID: order.ID,
		Credentials: &model.OutboundCredentials{
			Username: a.Username, Password: a.Password, PrivateKey: a.PrivateKey,
			PublicKey: a.PeerPublicKey, LocalAddresses: a.LocalAddresses,
		},
	}
	return proxy, outbound
}
