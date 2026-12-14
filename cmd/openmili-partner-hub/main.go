package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"time"

	"github.com/openmili/openmili-vpn/internal/providers"
	"github.com/openmili/openmili-vpn/internal/store"
)

type hubConfig struct {
	panelID     string
	panelSecret string
	webhook     string
	upstream    providers.Client
}

func main() {
	listen := flag.String("listen", ":8090", "HTTP listen address")
	dataDir := flag.String("data-dir", envOr("OPENMILI_HUB_DATA_DIR", "./partner-data"), "Directory for the settlement database")
	secret := flag.String("partner-secret", os.Getenv("OPENMILI_PARTNER_SECRET"), "Panel signing secret")
	flag.Parse()
	panelID := envOr("OPENMILI_PARTNER_ID", "openmili_official")
	cfg := hubConfig{
		panelID: panelID, panelSecret: *secret, webhook: os.Getenv("OPENMILI_PANEL_WEBHOOK_URL"),
		upstream: providers.Client{
			BaseURL: os.Getenv("OPENMILI_PROVIDER_URL"), PartnerID: envOr("OPENMILI_PROVIDER_ID", panelID), Secret: os.Getenv("OPENMILI_PROVIDER_SECRET"),
		},
	}
	ledger, err := store.OpenPartnerLedger(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	defer ledger.Close()
	server := &http.Server{Addr: *listen, Handler: hubHandler(cfg, ledger), ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	log.Printf("[openmili-partner-hub] listening on %s", *listen)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Print(err)
		os.Exit(1)
	}
}

func hubHandler(cfg hubConfig, ledger *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "openmili-partner-hub"})
	})
	relay := func(w http.ResponseWriter, r *http.Request) {
		if !providers.WebhookSecretConfigured(cfg.panelSecret) || !cfg.upstream.Configured() {
			hubError(w, http.StatusServiceUnavailable, "provider integration is not configured")
			return
		}
		body, ok := readHubBody(w, r)
		if !ok {
			return
		}
		if !providers.VerifyRequest(r, cfg.panelID, cfg.panelSecret, body) {
			hubError(w, http.StatusUnauthorized, "invalid panel signature")
			return
		}
		raw, status, err := cfg.upstream.Exchange(r.Context(), r.Method, r.URL.Path, r.URL.Query(), body)
		if err != nil || status < 200 || status >= 300 {
			hubError(w, http.StatusBadGateway, "provider request failed")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = w.Write(raw)
	}
	mux.HandleFunc("GET "+providers.CatalogPath, relay)
	mux.HandleFunc("POST "+providers.OrdersPath, relay)
	mux.HandleFunc("GET "+providers.ProxiesPath, relay)
	mux.HandleFunc("GET "+providers.UsagePath, relay)
	mux.HandleFunc("POST "+providers.RotatePath, relay)
	mux.HandleFunc("POST /v1/openmili/webhooks/provider", func(w http.ResponseWriter, r *http.Request) {
		if !providers.WebhookSecretConfigured(cfg.upstream.Secret) {
			hubError(w, http.StatusServiceUnavailable, "provider webhook is not configured")
			return
		}
		raw, ok := readHubBody(w, r)
		if !ok {
			return
		}
		if !providers.VerifyRequest(r, cfg.upstream.PartnerID, cfg.upstream.Secret, raw) {
			hubError(w, http.StatusUnauthorized, "invalid provider signature")
			return
		}
		ev, err := providers.ParseEvent(raw, cfg.upstream.PartnerID)
		if err != nil {
			hubError(w, http.StatusBadRequest, err.Error())
			return
		}
		fresh, err := ledger.RecordProviderEvent(ev)
		if err != nil {
			hubError(w, http.StatusInternalServerError, "could not record settlement")
			return
		}
		if cfg.webhook != "" {
			// Normalized provider fields stay intact. The panel uses its own signing identity.
			ev.PartnerID = cfg.panelID
			body, err := json.Marshal(ev)
			if err != nil {
				hubError(w, http.StatusInternalServerError, "could not prepare callback")
				return
			}
			if !providers.WebhookSecretConfigured(cfg.panelSecret) || providers.ForwardWebhook(r.Context(), cfg.webhook, cfg.panelID, cfg.panelSecret, body) != nil {
				hubError(w, http.StatusBadGateway, "settlement saved; panel callback needs retry")
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "duplicate": !fresh})
	})
	mux.HandleFunc("GET /v1/openmili/settlements", func(w http.ResponseWriter, r *http.Request) {
		if !providers.WebhookSecretConfigured(cfg.panelSecret) {
			hubError(w, http.StatusServiceUnavailable, "settlements are not configured")
			return
		}
		if !providers.VerifyRequest(r, cfg.panelID, cfg.panelSecret, nil) {
			hubError(w, http.StatusUnauthorized, "invalid panel signature")
			return
		}
		events, err := ledger.ListProviderLedger()
		if err != nil {
			hubError(w, http.StatusInternalServerError, "could not load settlements")
			return
		}
		var gross, commission int64
		for _, event := range events {
			g, c := int64(math.Round(event.GrossAmountUSD*100)), int64(math.Round(event.CommissionUSD*100))
			if event.IsRefund() {
				if g > 0 {
					g = -g
				}
				if c > 0 {
					c = -c
				}
			}
			gross += g
			commission += c
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"totalGmvUsd": float64(gross) / 100, "totalCommissionUsd": float64(commission) / 100, "events": events})
	})
	return mux
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func readHubBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		hubError(w, http.StatusBadRequest, "invalid request body")
		return nil, false
	}
	return raw, true
}

func hubError(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]string{"error": text})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
