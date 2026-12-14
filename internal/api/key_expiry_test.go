package api

import (
	"encoding/json"
	"github.com/openmili/openmili-vpn/internal/model"
	"testing"
	"time"
)

func TestApiKeyPauseAndExpiry(t *testing.T) {
	st, h := testConfigHandler(t)
	const url = "/api/v1/apikeys"
	requestConfig(t, h, "POST", url, map[string]any{"scope": "read", "name": "bad", "expiresAt": "2001-02-03"}, 400)
	requestConfig(t, h, "POST", url, map[string]any{"scope": "typo", "name": "bad"}, 400)
	res := requestConfig(t, h, "POST", url, map[string]any{"scope": "read", "name": "test", "expiresAt": time.Now().AddDate(0, 0, 10).Format(time.DateOnly)}, 201)
	var result struct {
		Key    model.AdminApiKey
		Secret string
	}
	if e := json.Unmarshal(res.Body.Bytes(), &result); e != nil {
		t.Fatal(e)
	}
	if _, ok := st.VerifyApiKey(result.Secret); !ok {
		t.Fatal("not issued")
	}
	for _, disabled := range []bool{true, false} {
		requestConfig(t, h, "PUT", url+"/"+result.Key.ID+"/state", map[string]any{"disabled": disabled}, 200)
		if _, ok := st.VerifyApiKey(result.Secret); ok == disabled {
			t.Fatal("state ignored")
		}
	}
	_, secret, e := st.CreateExpiringKey("old", "read", time.Now().Add(-time.Hour).Format(time.RFC3339))
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := st.VerifyApiKey(secret); ok {
		t.Fatal("expired key accepted")
	}
}
