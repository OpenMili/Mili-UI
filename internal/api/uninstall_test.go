package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/model"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestUninstallRequiresSessionAndCurrentPassword(t *testing.T) {
	st, password, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	server := NewServer(config.DefaultConfig(), st, nil, nil, nil, nil, nil)
	var calls int
	var purge bool
	server.queueUninstall = func(value bool) error { calls++; purge = value; return nil }
	mux := server.Handler()
	perform := func(method, path string, body any, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "http://panel.example.test"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://panel.example.test")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("HTTP %d, want %d: %s", response.Code, want, response.Body.String())
		}
		return response
	}
	const endpoint = "/api/v1/system/uninstall"
	perform(http.MethodPost, endpoint, map[string]any{"password": password}, nil, http.StatusUnauthorized)
	login := perform(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "admin", "password": password}, nil, http.StatusOK)
	cookies := login.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login did not create a session")
	}
	cookie := cookies[0]
	perform(http.MethodGet, endpoint, nil, cookie, http.StatusOK)
	perform(http.MethodPost, endpoint, map[string]string{"password": "incorrect password"}, cookie, http.StatusUnauthorized)
	if calls != 0 {
		t.Fatal("uninstall ran without password verification")
	}
	perform(http.MethodPost, endpoint, map[string]any{"password": password}, cookie, http.StatusAccepted)
	perform(http.MethodPost, endpoint, map[string]any{"password": password, "purgeData": true}, cookie, http.StatusConflict)
	if calls != 1 || purge {
		t.Fatal("expected one uninstall preserving data by default")
	}
}

func TestPanelHTTPSRedirectUsesCertificateHostAndListenerPort(t *testing.T) {
	st, _, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := "fixture-panel-cert"
	if err := st.SaveCertificate(model.ManagedCertificate{ID: id, Domain: "panel.example.test"}); err != nil {
		t.Fatal(err)
	}
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.ForceHTTPS, settings.PanelCertID = true, &id
	if err := st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.TLSListen = ":8443"
	mux := NewServer(cfg, st, nil, nil, nil, nil, nil).Handler()
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://192.0.2.10:8080/openmili", nil))
	if response.Code != http.StatusPermanentRedirect || response.Header().Get("Location") != "https://panel.example.test:8443/openmili" {
		t.Fatalf("unexpected HTTPS redirect %d %q", response.Code, response.Header().Get("Location"))
	}
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/api/v1/health", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("local readiness check returned %d", response.Code)
	}
}
