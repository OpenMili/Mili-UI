package providers

import (
	"testing"
	"time"
)

func TestPartnerHMACSignature(t *testing.T) {
	secret := "om_partner_secret"
	now := time.Unix(1735689600, 0).UTC()
	ts := "1735689600"
	body := `{"event":"order.paid","order_id":"ord_123"}`
	sig := SignRequest(secret, now.Unix(), "POST", "/v1/openmili/webhooks/provider", body)

	if !VerifyWebhookSignature(secret, ts, sig, "POST", "/v1/openmili/webhooks/provider", body, now) {
		t.Fatal("VerifyWebhookSignature failed for valid HMAC")
	}
	if VerifyWebhookSignature(secret, ts, "bad_sig", "POST", "/v1/openmili/webhooks/provider", body, now) {
		t.Fatal("VerifyWebhookSignature accepted invalid signature")
	}

}
