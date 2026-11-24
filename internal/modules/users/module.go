package users

import (
	"golang_boilerplate_module/internal/modules/users/application/usersusecases"
	"golang_boilerplate_module/internal/modules/users/infra/usershttp"
	"golang_boilerplate_module/internal/modules/users/infra/userspersistence"
	"golang_boilerplate_module/internal/modules/users/infra/usersproviders"

	"go.uber.org/fx"
)

var Module = fx.Module("users",
	fx.Provide(
		userspersistence.NewGORMUserRepository,
		usersproviders.NewBcryptPasswordHasher,
		usersusecases.NewAccountService,
		usersusecases.NewCreateUserUseCase,
		usersusecases.NewGetUserUseCase,
		usersusecases.NewGetMeUseCase,
		usersusecases.NewUpdateMeUseCase,
		usershttp.NewUserController,
	),
	fx.Invoke(usershttp.RegisterRoutes),
)
