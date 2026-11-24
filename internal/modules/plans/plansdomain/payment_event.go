package plansdomain

import (
	"encoding/json"
	"time"
)

// PaymentEvent is the log entry of a gateway webhook event. It is what makes
// webhook handling idempotent: an event is applied at most once.
type PaymentEvent struct {
	ID             int64
	GatewayEventID string
	GatewayName    string
	EventType      string
	SubscriptionID *int64
	UserID         *int64
	Payload        json.RawMessage
	Processed      bool
	ProcessedAt    *time.Time
	Error          *string
	CreatedAt      time.Time
}

// NewPaymentEvent builds the log entry of an incoming event. The payload is
// kept for auditing and is always valid JSON ("{}" when the gateway adapter
// provides none).
func NewPaymentEvent(gatewayName, gatewayEventID, eventType string, payload json.RawMessage) *PaymentEvent {
	if len(payload) == 0 || !json.Valid(payload) {
		payload = json.RawMessage("{}")
	}
	return &PaymentEvent{
		GatewayName:    gatewayName,
		GatewayEventID: gatewayEventID,
		EventType:      eventType,
		Payload:        payload,
	}
}

// MarkProcessed records that the event was applied.
func (e *PaymentEvent) MarkProcessed(now time.Time) {
	e.Processed = true
	e.ProcessedAt = &now
	e.Error = nil
}

// MarkFailed records why applying the event failed. The event stays
// unprocessed so the gateway retry applies it again.
func (e *PaymentEvent) MarkFailed(reason string) {
	e.Processed = false
	e.ProcessedAt = nil
	e.Error = &reason
}
