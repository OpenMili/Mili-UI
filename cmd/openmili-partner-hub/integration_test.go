package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openmili/openmili-vpn/internal/api"
	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/providers"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestSignedProviderCheckoutAndPersistentSettlement(t *testing.T) {
	const panelSecret = "local-fixture-panel-signing-key"
	const vendorSecret = "local-fixture-vendor-signing-key"
	const orderID = "fixture-order"
	offer := model.ResidentialOffer{SkuID: "fixture-sku", ProviderID: "fixture-provider", ProviderName: "Fixture Vendor", PriceUSD: 4.9, City: "Fixture"}
	var allocationFetches atomic.Int32
	vendor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !providers.VerifyRequest(r, "vendor-partner", vendorSecret, body) {
			http.Error(w, "signature", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case providers.CatalogPath:
			writeJSON(w, http.StatusOK, map[string]any{"offers": []model.ResidentialOffer{offer}})
		case providers.OrdersPath:
			var order providers.OrderRequest
			if err := json.Unmarshal(body, &order); err != nil || order.SkuID != offer.SkuID || order.Quantity != 1 {
				http.Error(w, "order", http.StatusBadRequest)
				return
			}
			writeJSON(w, http.StatusCreated, providers.OrderResponse{ID: orderID, CheckoutURL: "https://checkout.example.test/fixture-order"})
		case providers.ProxiesPath:
			if r.URL.Query().Get("order_id") != orderID {
				http.NotFound(w, r)
				return
			}
			allocationFetches.Add(1)
			writeJSON(w, http.StatusOK, map[string]any{"proxies": []providers.Allocation{{ID: "fixture-allocation", Host: "127.0.0.1", Port: 1080, Protocol: "socks5", Username: "fixture", Password: "fixture", ExitIP: "192.0.2.10"}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer vendor.Close()
	panelStore, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer panelStore.Close()
	if err := panelStore.SaveNode(model.ProxyNode{ID: "node-1", Tag: "buyer", Protocol: "http", Listen: "127.0.0.1", Port: 24443, Enabled: true, OutboundTag: "direct"}); err != nil {
		t.Fatal(err)
	}
	panel := httptest.NewUnstartedServer(nil)
	defer panel.Close()
	dir := t.TempDir()
	ledger, err := store.OpenPartnerLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer ledger.Close()
	cfg := hubConfig{panelID: "panel-partner", panelSecret: panelSecret, webhook: "http://" + panel.Listener.Addr().String() + "/api/v1/marketplace/webhooks",
		upstream: providers.Client{BaseURL: vendor.URL, PartnerID: "vendor-partner", Secret: vendorSecret}}
	hub := httptest.NewServer(hubHandler(cfg, ledger))
	defer hub.Close()
	panelCfg := config.DefaultConfig()
	panelCfg.DevNoAuth, panelCfg.PartnerHubURL, panelCfg.PartnerID, panelCfg.PartnerSecret = true, hub.URL, cfg.panelID, panelSecret
	manager := core.NewManager(panelStore, "sing-box-fixture-missing", 0)
	panel.Config.Handler = api.NewServer(panelCfg, panelStore, manager, nil, nil, nil, nil).Handler()
	panel.Start()

	call := func(method, url string, body []byte, partner, secret string, want int) []byte {
		t.Helper()
		r, err := http.NewRequest(method, url, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if secret != "" {
			providers.SetSignature(r, partner, secret, body)
		}
		resp, err := panel.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("%s %s returned HTTP %d: %s, %v", method, url, resp.StatusCode, raw, err)
		}
		return raw
	}
	raw := call(http.MethodPost, panel.URL+"/api/v1/marketplace/orders", []byte(`{"skuId":"fixture-sku","bindNodeId":"node-1"}`), "", "", http.StatusCreated)
	var order model.ProviderOrder
	if err := json.Unmarshal(raw, &order); err != nil || order.ID != orderID || order.Status != "pending" || order.CheckoutURL == "" {
		t.Fatalf("invalid pending order: %v", err)
	}
	before, err := panelStore.ListProvisionedProxies()
	if err != nil || len(before) != 0 {
		t.Fatal("pending checkout provisioned an outbound")
	}
	paidTime := time.Now().UTC().Truncate(time.Second)
	event := func(id, kind string, at time.Time) []byte {
		raw, err := json.Marshal(map[string]any{"event_id": id, "event": kind, "order_id": orderID, "sku_id": offer.SkuID, "partner_id": "vendor-partner",
			"gross_amount_usd": 4.9, "commission_usd": 0.98, "occurred_at": at.Format(time.RFC3339)})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	callback := hub.URL + "/v1/openmili/webhooks/provider"
	paid := event("payment-1", "order.paid", paidTime)
	call(http.MethodPost, callback, paid, "vendor-partner", vendorSecret, http.StatusOK)
	call(http.MethodPost, callback, paid, "vendor-partner", vendorSecret, http.StatusOK)
	proxies, err := panelStore.ListProvisionedProxies()
	if err != nil || len(proxies) != 1 || proxies[0].ProviderAllocationID != "fixture-allocation" || allocationFetches.Load() != 1 {
		t.Fatal("callback did not provision exactly once")
	}
	node, err := panelStore.GetNode("node-1")
	if err != nil || node.OutboundTag != proxies[0].OutboundTag {
		t.Fatal("verified allocation was not bound")
	}
	raw = call(http.MethodGet, hub.URL+"/v1/openmili/settlements", nil, cfg.panelID, panelSecret, http.StatusOK)
	var settled struct {
		TotalGmvUsd float64
		Events      []model.PartnerWebhookEvent
	}
	if err := json.Unmarshal(raw, &settled); err != nil || settled.TotalGmvUsd != 4.9 || len(settled.Events) != 1 {
		t.Fatal("duplicate callback affected settlement")
	}
	call(http.MethodPost, callback, event("refund-1", "order.refunded", paidTime.Add(time.Second)), "vendor-partner", vendorSecret, http.StatusOK)
	current, err := panelStore.GetProviderOrder(orderID)
	if err != nil || current.Status != "refunded" {
		t.Fatal("refund did not update the order")
	}
	tags, err := manager.AvailableOutboundTags()
	if err != nil || tags[node.OutboundTag] {
		t.Fatal("refunded outbound remains available")
	}
	hub.Close()
	if err := ledger.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.OpenPartnerLedger(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	events, err := reopened.ListProviderLedger()
	if err != nil || len(events) != 2 {
		t.Fatal("settlements did not survive database reopen")
	}
}
