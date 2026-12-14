package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/openmili/openmili-vpn/internal/config"
	"github.com/openmili/openmili-vpn/internal/core"
	"github.com/openmili/openmili-vpn/internal/store"
)

func TestAdminSettingsUpdateCommitsCredentialsOnlyAfterValidation(t *testing.T) {
	dir := t.TempDir()
	st, initialPassword, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	handler := NewServer(config.DefaultConfig(), st, core.NewManager(st, "sing-box-audit-missing-binary", 0), nil, nil, nil, nil).Handler()
	req := func(method, path, token, key string, data any) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if key != "" {
			r.Header.Set("X-API-Key", key)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	login := req(http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{"username": "admin", "password": initialPassword})
	var session struct{ Token string }
	if login.Code != http.StatusOK || json.Unmarshal(login.Body.Bytes(), &session) != nil || session.Token == "" {
		t.Fatalf("initial login failed, HTTP %d", login.Code)
	}
	const newPassword = "test-password-after-save"
	patch := map[string]string{"newPassword": newPassword, "webPath": "invalid-path"}
	if w := req(http.MethodPut, "/api/v1/settings", session.Token, "", patch); w.Code != http.StatusBadRequest {
		t.Fatalf("expected invalid settings to be rejected, got HTTP %d", w.Code)
	}
	if !st.VerifyAdminLogin("admin", initialPassword) || st.VerifyAdminLogin("admin", newPassword) {
		t.Fatal("invalid settings changed login credentials")
	}
	_, apiKey, err := st.CreateApiKey("settings regression", "read-write")
	if err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range [][2]string{
		{"GET", "/api/v1/system/updates"}, {"POST", "/api/v1/system/updates/check"},
		{"GET", "/api/v1/system/updates/downloads"},
		{"GET", "/api/v1/system/updates/core/versions"}, {"PUT", "/api/v1/system/updates/core/target"},
		{"POST", "/api/v1/routing/rules/reset"},
	} {
		method, path := endpoint[0], endpoint[1]
		for _, key := range []string{"", apiKey} {
			if w := req(method, path, "", key, nil); w.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s allowed without admin session: %d", method, path, w.Code)
			}
		}
	}
	if w := req("GET", "/api/v1/system/updates", session.Token, "", nil); w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("update snapshot %d", w.Code)
	}
	patch["webPath"] = "/test-panel"
	if w := req(http.MethodPut, "/api/v1/settings", "", apiKey, patch); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected settings mutation to require a session, got HTTP %d", w.Code)
	}
	if w := req(http.MethodGet, "/api/v1/backup/export", "", apiKey, nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected secret backup export to require a session, got HTTP %d", w.Code)
	}
	if w := req(http.MethodPut, "/api/v1/settings", session.Token, "", patch); w.Code != http.StatusOK {
		t.Fatalf("initial session could not apply valid settings, HTTP %d, %s", w.Code, w.Body.String())
	}
	settings, err := st.GetSettings()
	if err != nil || settings.WebPath != "/test-panel" || !st.VerifyAdminLogin("admin", newPassword) {
		t.Fatal("validated credentials and settings did not commit together")
	}
	if w := req(http.MethodGet, "/api/v1/settings", session.Token, "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected previous session to be revoked, got HTTP %d", w.Code)
	}
}
