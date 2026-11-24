package users

import (
	"golang_boilerplate_module/internal/modules/users/application/usersusecases"
	"golang_boilerplate_module/internal/modules/users/infra/usershttp"
	"golang_boilerplate_module/internal/modules/users/infra/userspersistence"
	"golang_boilerplate_module/internal/modules/users/infra/usersproviders"
	"golang_boilerplate_module/internal/shared/infra/wiring"

	"go.uber.org/fx"
)

var Module = fx.Module("users",
	fx.Provide(
		userspersistence.NewGORMUserRepository,
		usersproviders.NewBcryptPasswordHasher,
		usersusecases.NewAccountService, // userscontract.Accounts, the module's public API
		usershttp.NewUserController,
	),
	wiring.UseCase[usersusecases.CreateUserInput, usersusecases.UserOutput]("users.create_user", usersusecases.NewCreateUserUseCase),
	wiring.UseCase[usersusecases.GetUserInput, usersusecases.UserOutput]("users.get_user", usersusecases.NewGetUserUseCase),
	wiring.UseCase[usersusecases.GetMeInput, usersusecases.ProfileOutput]("users.get_me", usersusecases.NewGetMeUseCase),
	wiring.UseCase[usersusecases.UpdateMeInput, usersusecases.ProfileOutput]("users.update_me", usersusecases.NewUpdateMeUseCase),
	fx.Invoke(usershttp.RegisterRoutes),
)
