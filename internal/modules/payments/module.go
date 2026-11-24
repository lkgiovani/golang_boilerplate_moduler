// Package payments holds the payment gateway adapters. It implements the
// ports the plans module defines (plansprovider); it has no domain of its own.
package payments

import (
	"fmt"
	"sort"

	"golang_boilerplate_module/internal/config"
	stripeadapter "golang_boilerplate_module/internal/modules/payments/infra/stripe"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"

	"go.uber.org/fx"
)

// Gateway is what every adapter provides: the billing operations and the
// webhook parser of one payment gateway.
type Gateway interface {
	plansprovider.PaymentGateway
	plansprovider.WebhookParser
}

// gatewayFactory constructs an adapter from the shared Config.
type gatewayFactory func(*config.Config) Gateway

// registry holds the known adapters. Adding a gateway = one line + a new infra package.
var registry = map[string]gatewayFactory{
	stripeadapter.GatewayName: func(cfg *config.Config) Gateway { return stripeadapter.NewStripeGateway(cfg) },
}

// provideGateway returns the adapter selected by cfg.PaymentGateway.Name.
// Unknown names fail fast (fatal fx startup).
func provideGateway(cfg *config.Config) (Gateway, error) {
	name := cfg.PaymentGateway.Name
	factory, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("payment gateway %q not registered (registered: %v)", name, registeredNames())
	}
	return factory(cfg), nil
}

func registeredNames() []string {
	names := make([]string, 0, len(registry))
	for k := range registry {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

var Module = fx.Module("payments",
	fx.Provide(
		fx.Annotate(provideGateway, fx.As(new(plansprovider.PaymentGateway)), fx.As(new(plansprovider.WebhookParser))),
	),
)
