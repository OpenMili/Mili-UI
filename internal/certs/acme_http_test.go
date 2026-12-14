package certs

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHTTP01ServesOnlyCurrentChallenge(t *testing.T) {
	handler := &http01Handler{host: "panel.example.test", responses: make(map[string]string)}
	cleanup, err := handler.publish("fixture-token", "fixture-response")
	if err != nil {
		t.Fatal(err)
	}
	check := func(host string, status int) string {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://"+host+"/.well-known/acme-challenge/fixture-token", nil))
		if response.Code != status {
			t.Fatalf("HTTP %d, want %d", response.Code, status)
		}
		return response.Body.String()
	}
	if got := check("panel.example.test", http.StatusOK); got != "fixture-response" {
		t.Fatal("unexpected challenge response")
	}
	check("other.example.test", http.StatusNotFound)
	cleanup()
	check("panel.example.test", http.StatusNotFound)
}

func TestWebrootChallengePublishesAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	publish, closeRoot, err := openWebrootChallenge(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRoot()
	cleanup, err := publish("fixture-token", "fixture-response")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".well-known", "acme-challenge", "fixture-token")
	if data, err := os.ReadFile(path); err != nil || string(data) != "fixture-response" {
		t.Fatal("challenge was not published")
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("challenge was not removed")
	}
}
