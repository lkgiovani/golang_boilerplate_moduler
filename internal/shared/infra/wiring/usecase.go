// Package wiring holds fx helpers shared by the module composition roots.
package wiring

import (
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/providers"
	"golang_boilerplate_module/internal/shared/infra/observability"

	"go.uber.org/fx"
)

// UseCase registers a use case constructor and wraps the result with the
// observability decorator. ctor must return usecase.UseCase[In, Out]; since
// fx keys values by type, every use case needs its own input type.
func UseCase[In, Out any](name string, ctor any) fx.Option {
	return fx.Options(
		fx.Provide(ctor),
		fx.Decorate(func(uc usecase.UseCase[In, Out], logger providers.LoggerProvider) usecase.UseCase[In, Out] {
			return observability.Instrument(name, uc, logger)
		}),
	)
}
