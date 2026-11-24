package security

import (
	"golang_boilerplate_module/internal/modules/security/application/securityusecases"
	"golang_boilerplate_module/internal/modules/security/infra/securityhttp"
	"golang_boilerplate_module/internal/modules/security/infra/securitypersistence"
	"golang_boilerplate_module/internal/modules/security/securitydomain"
	"golang_boilerplate_module/internal/modules/security/securityprovider"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/wiring"

	"go.uber.org/fx"
)

var Module = fx.Module("security",
	fx.Provide(
		securitypersistence.NewGORMSecurityRepository,
		securitydomain.DefaultPolicy,
		securityprovider.NewBlockChecker,
		securityprovider.NewActivityReporter,
		securityhttp.NewSecurityController,
	),
	wiring.UseCase[securityusecases.RecordActivityInput, usecase.None]("security.record_activity", securityusecases.NewRecordActivityUseCase),
	wiring.UseCase[securityusecases.CheckBlockInput, securityusecases.CheckBlockOutput]("security.check_block", securityusecases.NewCheckBlockUseCase),
	wiring.UseCase[securityusecases.UnblockUserInput, usecase.None]("security.unblock_user", securityusecases.NewUnblockUserUseCase),
	fx.Invoke(securityhttp.RegisterRoutes),
)
