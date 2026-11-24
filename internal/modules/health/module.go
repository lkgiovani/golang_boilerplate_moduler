package health

import "go.uber.org/fx"

var Module = fx.Module("health",
	fx.Provide(NewChecks, NewController),
	fx.Invoke(RegisterRoutes),
)
