package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"
)

// With an empty secret the HMAC key is empty, so anyone can sign a webhook.
// The gateway must refuse to verify rather than accept such a signature.
func TestParseEvent_RejectsEmptyWebhookSecret(t *testing.T) {
	gateway := &StripeGateway{webhookSecret: ""}

	payload := []byte(`{"id":"evt_forged","object":"event","api_version":"2025-08-27.basil","type":"checkout.session.completed","data":{"object":{}}}`)
	timestamp := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(""))
	fmt.Fprintf(mac, "%d.%s", timestamp, payload)
	signature := fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))

	if _, err := gateway.ParseEvent(payload, signature); err == nil {
		t.Fatal("a webhook signed with an empty secret must be rejected")
	}
}
