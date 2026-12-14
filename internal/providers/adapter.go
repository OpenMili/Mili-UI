package providers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func SignRequest(secret string, timestamp int64, method, path, body string) string {
	payload := fmt.Sprintf("%d.%s.%s.%s", timestamp, strings.ToUpper(method), path, body)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// WebhookSecretConfigured excludes the public key shipped with older demos.
func WebhookSecretConfigured(secret string) bool {
	secret = strings.TrimSpace(secret)
	return secret != "" && secret != "om_partner_dev_secret_2026"
}

func VerifyWebhookSignature(secret, tsHeader, sigHeader, method, path, body string, now time.Time) bool {
	if !WebhookSecretConfigured(secret) || sigHeader == "" {
		return false
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(tsHeader), 10, 64)
	if err != nil {
		return false
	}
	current := now.Unix()
	if ts < current-900 || ts > current+900 {
		return false
	}
	expected := SignRequest(secret, ts, method, path, body)
	sig := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(sigHeader)), "sha256=")
	return hmac.Equal([]byte(expected), []byte(sig))
}
