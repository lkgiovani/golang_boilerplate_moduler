package plansrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
)

// PaymentEventRepository stores the webhook event log.
type PaymentEventRepository interface {
	// AddIfAbsent stores the event unless (gateway, event id) is already logged.
	AddIfAbsent(ctx context.Context, event *plansdomain.PaymentEvent) error
	// LockByGatewayEventID loads the event and locks it until the surrounding
	// transaction ends, so concurrent deliveries are applied once. Must be
	// called inside TxManager.WithinTx. Returns ENOTFOUND when absent.
	LockByGatewayEventID(ctx context.Context, gatewayName, gatewayEventID string) (*plansdomain.PaymentEvent, error)
	GetByGatewayEventID(ctx context.Context, gatewayName, gatewayEventID string) (*plansdomain.PaymentEvent, error)
	Save(ctx context.Context, event *plansdomain.PaymentEvent) error
}
