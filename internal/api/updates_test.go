package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/openmili/openmili-vpn/internal/edition"
)

func TestDockerMenuStatus(t *testing.T) {
	_, h := testConfigHandler(t)
	for _, tc := range []struct{ container, host, want string }{
		{"", "1", ""}, {"1", "", "external"}, {"1", "1", "managed"},
	} {
		t.Setenv("MILI_CONTAINER", tc.container)
		t.Setenv("MILI_HOST_MENU", tc.host)
		response := requestConfig(t, h, "GET", "/api/v1/system/updates", nil, 200)
		var info struct{ Docker string }
		if json.Unmarshal(response.Body.Bytes(), &info) != nil || info.Docker != tc.want {
			t.Fatalf("wanted %q, got %q", tc.want, info.Docker)
		}
	}
}

func TestCoreUpdatePreference(t *testing.T) {
	st, h := testConfigHandler(t)
	const base = "/api/v1/system/updates"
	const path = base + "/core/target"
	snapshot := func(want string) {
		t.Helper()
		w := requestConfig(t, h, "GET", base, nil, 200)
		var info struct{ CoreTarget, Edition string }
		if json.Unmarshal(w.Body.Bytes(), &info) != nil || info.CoreTarget != want || info.Edition != edition.Name {
			t.Fatalf("expected %s, got %s", want, w.Body.String())
		}
	}
	s, err := st.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	s.CoreVersionPinned = "1.11.4"
	if err := st.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	snapshot("latest")
	downloads := requestConfig(t, h, "GET", base+"/downloads", nil, 200)
	if downloads.Header().Get("Cache-Control") != "private, no-store" || !bytes.Contains(downloads.Body.Bytes(), []byte(`"files":[]`)) {
		t.Fatal("unexpected uncached response", downloads.Body.String())
	}
	requestConfig(t, h, "PUT", path, map[string]string{"target": "keep"}, 200)
	snapshot("keep")
	for _, v := range []string{"", "v1.0.0-rc.1", "1.11", "v1.01.2", "0.1.2\n", "https://example.org/binary", "1.2.3;echo"} {
		requestConfig(t, h, "PUT", path, map[string]string{"target": v}, 400)
	}
	req := httptest.NewRequest("PUT", path, bytes.NewBufferString(`{"target":"latest"}`))
	req.Header.Set("Origin", "https://elsewhere.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	requestConfig(t, h, "PUT", "/api/v1/settings", map[string]string{"coreUpdateTarget": "1.0.0"}, 200)
	snapshot("keep")
	requestConfig(t, h, "PUT", path, map[string]string{"target": "latest"}, 200)
	snapshot("latest")
	saved, err := st.GetSettings()
	if err != nil || saved.AdminUsername != s.AdminUsername || saved.CoreVersionPinned != s.CoreVersionPinned {
		t.Fatal("unrelated settings changed")
	}
	saved.CoreUpdateTarget = "$(untrusted)"
	if err := st.SaveSettings(saved); err != nil {
		t.Fatal(err)
	}
	snapshot("keep")
}
