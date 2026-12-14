package api

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/providers"
	"github.com/openmili/openmili-vpn/internal/store"
)

func (s *Server) providerClient() providers.Client {
	return providers.Client{BaseURL: s.cfg.PartnerHubURL, PartnerID: s.cfg.PartnerID, Secret: s.cfg.PartnerSecret}
}

func writeProviderError(w http.ResponseWriter, err error) {
	if errors.Is(err, providers.ErrNotConfigured) {
		writeErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeErr(w, http.StatusBadGateway, err.Error())
}

func (s *Server) handleListOffers(w http.ResponseWriter, r *http.Request) {
	client := s.providerClient()
	if !client.Configured() {
		writeJSON(w, http.StatusOK, []model.ResidentialOffer{})
		return
	}
	offers, err := client.Catalog(r.Context())
	if err != nil {
		writeProviderError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, offers)
}

func (s *Server) handlePurchaseOffer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SkuID      string `json:"skuId"`
		BindNodeID string `json:"bindNodeId"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.SkuID) == "" {
		writeErr(w, http.StatusBadRequest, "order requires a SKU")
		return
	}
	if req.BindNodeID != "" {
		if _, err := s.store.GetNode(req.BindNodeID); err != nil {
			writeErr(w, http.StatusBadRequest, "specified node was not found")
			return
		}
	}
	offers, err := s.providerClient().Catalog(r.Context())
	if err != nil {
		writeProviderError(w, err)
		return
	}
	for _, offer := range offers {
		if offer.SkuID == req.SkuID {
			s.createProviderCheckout(w, r, offer, req.BindNodeID, "")
			return
		}
	}
	writeErr(w, http.StatusNotFound, "offer not found")
}

func (s *Server) createProviderCheckout(w http.ResponseWriter, r *http.Request, offer model.ResidentialOffer, bindNode, parent string) {
	checkout, err := s.providerClient().CreateOrder(r.Context(), providers.OrderRequest{SkuID: offer.SkuID, Quantity: 1, RenewOrderID: parent})
	if err != nil {
		writeProviderError(w, err)
		return
	}
	if checkout.ID == parent {
		writeErr(w, http.StatusBadGateway, "provider must return a distinct renewal checkout")
		return
	}
	order, err := s.store.SavePendingOrder(model.ProviderOrder{
		ID: checkout.ID, Offer: offer, CheckoutURL: checkout.CheckoutURL,
		BindNodeID: bindNode, ParentOrderID: parent, Status: "pending", CreatedAt: time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "save pending provider order failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, order)
}

func (s *Server) activeProviderProxy(w http.ResponseWriter, id string) (model.ProvisionedResidentialProxy, model.ProviderOrder, bool) {
	var empty model.ProvisionedResidentialProxy
	var noOrder model.ProviderOrder
	proxies, err := s.store.ListProvisionedProxies()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load provider inventory failed")
		return empty, noOrder, false
	}
	for _, proxy := range proxies {
		if proxy.ID != id || proxy.ProviderAllocationID == "" || proxy.Status != "active" {
			continue
		}
		order, err := s.store.GetProviderOrder(proxy.OrderID)
		if err == nil && order.Status == "active" {
			return proxy, order, true
		}
		break
	}
	writeErr(w, http.StatusNotFound, "active provider allocation not found")
	return empty, noOrder, false
}

func (s *Server) handleRotateResidentialIP(w http.ResponseWriter, r *http.Request) {
	proxy, order, ok := s.activeProviderProxy(w, r.PathValue("id"))
	if !ok {
		return
	}
	client := s.providerClient()
	if err := client.JSON(r.Context(), http.MethodPost, providers.RotatePath, nil, map[string]string{
		"order_id": order.ID, "allocation_id": proxy.ProviderAllocationID,
	}, nil); err != nil {
		writeProviderError(w, err)
		return
	}
	allocations, err := client.Allocations(r.Context(), order.ID)
	if err != nil {
		writeProviderError(w, err)
		return
	}
	if err := s.store.RefreshProviderAllocations(order.ID, allocations); err != nil {
		writeErr(w, http.StatusConflict, "provider inventory changed; refresh the order")
		return
	}
	if !s.applyCore(w) {
		return
	}
	writeOK(w)
}

func (s *Server) handleRenewResidential(w http.ResponseWriter, r *http.Request) {
	_, order, ok := s.activeProviderProxy(w, r.PathValue("id"))
	if ok {
		s.createProviderCheckout(w, r, order.Offer, "", order.ID)
	}
}

func verifiedEvents(events []model.PartnerWebhookEvent) []model.PartnerWebhookEvent {
	verified := make([]model.PartnerWebhookEvent, 0, len(events))
	for _, ev := range events {
		if ev.PartnerID != "" && ev.SignatureValid {
			verified = append(verified, ev)
		}
	}
	return verified
}

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	events, err := s.store.ListWebhookEvents()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load provider events failed")
		return
	}
	writeJSON(w, http.StatusOK, verifiedEvents(events))
}

func (s *Server) handleReceivePartnerWebhook(w http.ResponseWriter, r *http.Request) {
	if !providers.WebhookSecretConfigured(s.cfg.PartnerSecret) {
		writeErr(w, http.StatusServiceUnavailable, "provider webhook is not configured")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "could not read webhook")
		return
	}
	if !providers.VerifyRequest(r, s.cfg.PartnerID, s.cfg.PartnerSecret, raw) {
		writeErr(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}
	event, err := providers.ParseEvent(raw, s.cfg.PartnerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	exists, err := s.store.HasProviderEvent(event.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "lookup webhook failed")
		return
	}
	if exists {
		if s.coreMgr.ApplyStatus() == "pending" && !s.applyCore(w) {
			return
		}
		writeOK(w)
		return
	}
	order, err := s.store.GetProviderOrder(event.OrderID)
	if errors.Is(err, store.ErrNotFound) || (err == nil && order.Offer.SkuID != event.SkuID) {
		writeErr(w, http.StatusConflict, "event does not match a saved provider order")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "load provider order failed")
		return
	}
	var allocations []providers.Allocation
	if (event.Event == "order.paid" || event.Event == "order.renewed") && order.Status != "refunded" && event.OccurredAt >= order.LastEventAt {
		id := order.ID
		if order.ParentOrderID != "" {
			id = order.ParentOrderID
		}
		allocations, err = s.providerClient().Allocations(r.Context(), id)
		if err != nil {
			writeProviderError(w, err)
			return
		}
	}
	changed, err := s.store.ApplyProviderEvent(event, allocations)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "commit provider event failed")
		return
	}
	if changed && !s.applyCore(w) {
		return
	}
	writeOK(w)
}
