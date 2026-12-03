package plansusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// HandleWebhookInput is an already authenticated, canonical gateway event.
type HandleWebhookInput struct {
	GatewayName string
	Event       *plansprovider.PaymentEvent
}

// HandleWebhookUseCase applies a gateway event to the local subscription.
//
// Each event is applied at most once: it is logged first, then the state
// change and the "processed" mark are committed in one transaction. If the
// change fails nothing is marked processed, so the gateway retry applies it.
type HandleWebhookUseCase struct {
	subscriptions plansrepo.SubscriptionRepository
	events        plansrepo.PaymentEventRepository
	tx            providers.TxManager
	logger        providers.LoggerProvider
}

func NewHandleWebhookUseCase(
	subscriptions plansrepo.SubscriptionRepository,
	events plansrepo.PaymentEventRepository,
	tx providers.TxManager,
	logger providers.LoggerProvider,
) usecase.UseCase[HandleWebhookInput, usecase.None] {
	return &HandleWebhookUseCase{subscriptions: subscriptions, events: events, tx: tx, logger: logger}
}

func (uc *HandleWebhookUseCase) Execute(ctx context.Context, input HandleWebhookInput) (usecase.None, error) {
	evt := input.Event
	if evt == nil {
		return usecase.None{}, plansdomain.InvalidGatewayEvent()
	}

	record := plansdomain.NewPaymentEvent(input.GatewayName, evt.GatewayEventID, string(evt.Type), evt.RawPayload)
	if err := uc.events.AddIfAbsent(ctx, record); err != nil {
		return usecase.None{}, err
	}

	err := uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		logged, err := uc.events.LockByGatewayEventID(ctx, input.GatewayName, evt.GatewayEventID)
		if err != nil {
			return err
		}
		if logged.Processed {
			return nil // duplicate delivery
		}
		if err := uc.apply(ctx, input.GatewayName, evt); err != nil {
			return err
		}
		logged.MarkProcessed(time.Now())
		return uc.events.Save(ctx, logged)
	})
	if err != nil {
		uc.recordFailure(ctx, input.GatewayName, evt.GatewayEventID, err)
		return usecase.None{}, err
	}
	return usecase.None{}, nil
}

// apply routes the canonical event to the subscription behavior it describes.
func (uc *HandleWebhookUseCase) apply(ctx context.Context, gatewayName string, evt *plansprovider.PaymentEvent) error {
	switch evt.Type {
	case plansprovider.PaymentEventCheckoutCompleted:
		return uc.onSubscription(ctx, evt.OccurredAt, uc.byCheckout(gatewayName, evt), func(sub *plansdomain.Subscription) error {
			sub.Activate(evt.GatewaySubscriptionRef)
			return nil
		})
	case plansprovider.PaymentEventPaymentSucceeded:
		return uc.onSubscription(ctx, evt.OccurredAt, uc.byGatewaySubscription(gatewayName, evt), func(sub *plansdomain.Subscription) error {
			sub.ConfirmPayment(evt.CurrentPeriodStart, evt.CurrentPeriodEnd)
			return nil
		})
	case plansprovider.PaymentEventPaymentFailed:
		return uc.onSubscription(ctx, evt.OccurredAt, uc.byGatewaySubscription(gatewayName, evt), func(sub *plansdomain.Subscription) error {
			sub.MarkPastDue()
			return nil
		})
	case plansprovider.PaymentEventSubscriptionUpdated:
		return uc.onSubscription(ctx, evt.OccurredAt, uc.byGatewaySubscription(gatewayName, evt), func(sub *plansdomain.Subscription) error {
			return sub.SyncFromGateway(evt.Status, evt.CancelAtPeriodEnd)
		})
	case plansprovider.PaymentEventSubscriptionCanceled:
		return uc.onSubscription(ctx, evt.OccurredAt, uc.byGatewaySubscription(gatewayName, evt), func(sub *plansdomain.Subscription) error {
			sub.Cancel(time.Now())
			return nil
		})
	default:
		// Events with no local meaning are acknowledged so the gateway stops retrying.
		uc.logger.WithContext(ctx).Info("gateway event with no local effect", "eventType", string(evt.Type), "eventId", evt.GatewayEventID)
		return nil
	}
}

type subscriptionLookup func(ctx context.Context) (*plansdomain.Subscription, error)

// byCheckout finds the subscription a completed checkout paid for: by the
// checkout session when the gateway reports it, otherwise (or for
// subscriptions created before sessions were tracked) by the customer.
func (uc *HandleWebhookUseCase) byCheckout(gatewayName string, evt *plansprovider.PaymentEvent) subscriptionLookup {
	byCustomer := uc.byCustomer(gatewayName, evt)
	if evt.GatewayCheckoutSessionRef == "" {
		return byCustomer
	}
	return func(ctx context.Context) (*plansdomain.Subscription, error) {
		sub, err := uc.subscriptions.GetByCheckoutSessionID(ctx, gatewayName, evt.GatewayCheckoutSessionRef)
		if errs.IsNotFound(err) && byCustomer != nil {
			return byCustomer(ctx)
		}
		return sub, err
	}
}

func (uc *HandleWebhookUseCase) byCustomer(gatewayName string, evt *plansprovider.PaymentEvent) subscriptionLookup {
	if evt.GatewayCustomerRef == "" {
		return nil
	}
	return func(ctx context.Context) (*plansdomain.Subscription, error) {
		return uc.subscriptions.GetOpenByGatewayCustomerID(ctx, gatewayName, evt.GatewayCustomerRef)
	}
}

func (uc *HandleWebhookUseCase) byGatewaySubscription(gatewayName string, evt *plansprovider.PaymentEvent) subscriptionLookup {
	if evt.GatewaySubscriptionRef == "" {
		return nil
	}
	return func(ctx context.Context) (*plansdomain.Subscription, error) {
		return uc.subscriptions.GetByGatewaySubscriptionID(ctx, gatewayName, evt.GatewaySubscriptionRef)
	}
}

// onSubscription loads the subscription an event refers to, applies the
// change and saves it. Events older than the last one applied are skipped. Events about subscriptions this system does not know
// are acknowledged: retrying would never make them appear.
func (uc *HandleWebhookUseCase) onSubscription(ctx context.Context, occurredAt time.Time, find subscriptionLookup, change func(*plansdomain.Subscription) error) error {
	if find == nil {
		return nil
	}
	sub, err := find(ctx)
	if errs.IsNotFound(err) {
		uc.logger.WithContext(ctx).Warn("gateway event for a subscription unknown locally")
		return nil
	}
	if err != nil {
		return err
	}
	// Reload under a row lock: two events about the same subscription (or
	// an event and a user cancellation) must not overwrite each other.
	sub, err = uc.subscriptions.LockByID(ctx, sub.ID())
	if err != nil {
		return err
	}
	if !sub.AcceptEvent(occurredAt) {
		uc.logger.WithContext(ctx).Info("stale gateway event ignored", "subscriptionId", sub.ID())
		return nil
	}
	if err := change(sub); err != nil {
		return err
	}
	_, err = uc.subscriptions.Save(ctx, sub)
	return err
}

// recordFailure keeps the reason of a failed event for auditing. Best effort:
// the original error is what the caller gets.
func (uc *HandleWebhookUseCase) recordFailure(ctx context.Context, gatewayName, gatewayEventID string, cause error) {
	logged, err := uc.events.GetByGatewayEventID(ctx, gatewayName, gatewayEventID)
	if err == nil {
		logged.MarkFailed(cause.Error())
		err = uc.events.Save(ctx, logged)
	}
	if err != nil {
		uc.logger.WithContext(ctx).Warn("failed to record webhook failure", "eventId", gatewayEventID, "error", err.Error())
	}
}
