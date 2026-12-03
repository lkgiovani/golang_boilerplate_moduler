package auth

import (
	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/application/authusecases"
	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/infra/authhttp"
	"golang_boilerplate_module/internal/modules/auth/infra/authpersistence"
	"golang_boilerplate_module/internal/modules/auth/infra/authproviders"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"
	"golang_boilerplate_module/internal/shared/infra/wiring"

	"go.uber.org/fx"
)

var Module = fx.Module("auth",
	fx.Provide(
		authpersistence.NewGORMRefreshTokenRepository,
		authpersistence.NewGORMVerificationTokenRepository,
		authproviders.NewJWTTokenProvider,
		authproviders.NewCacheTokenBlacklist,
		authproviders.NewEmailVerificationMailer,
		authhttp.NewAuthController,
		newPolicy,
		fx.Annotate(authhttp.NewAuthMiddleware, fx.As(fx.Self()), fx.As(new(httpauth.Authenticator))),
	),
	wiring.UseCase[authusecases.RegisterInput, authusecases.SessionOutput]("auth.register", authusecases.NewRegisterUseCase),
	wiring.UseCase[authusecases.LoginInput, authusecases.SessionOutput]("auth.login", authusecases.NewLoginUseCase),
	wiring.UseCase[authusecases.RefreshTokenInput, authusecases.TokensOutput]("auth.refresh_token", authusecases.NewRefreshTokenUseCase),
	wiring.UseCase[authusecases.LogoutInput, usecase.None]("auth.logout", authusecases.NewLogoutUseCase),
	wiring.UseCase[authusecases.ConfirmEmailInput, usecase.None]("auth.confirm_email", authusecases.NewConfirmEmailUseCase),
	wiring.UseCase[authusecases.ForgotPasswordInput, usecase.None]("auth.forgot_password", authusecases.NewForgotPasswordUseCase),
	wiring.UseCase[authusecases.ResetPasswordInput, usecase.None]("auth.reset_password", authusecases.NewResetPasswordUseCase),
	wiring.UseCase[authusecases.ChangePasswordInput, usecase.None]("auth.change_password", authusecases.NewChangePasswordUseCase),
	wiring.UseCase[authusecases.ResendVerificationInput, usecase.None]("auth.resend_verification", authusecases.NewResendVerificationUseCase),
	wiring.UseCase[authusecases.AuthenticateInput, authdomain.TokenClaims]("auth.authenticate", authusecases.NewAuthenticateUseCase),
	fx.Invoke(authhttp.RegisterRoutes),
)

// newPolicy hands the sign-in policy to the use cases, which must not read
// the configuration themselves.
func newPolicy(cfg *config.Config) authusecases.Policy {
	return authusecases.Policy{RequireEmailVerification: cfg.Auth.RequireEmailVerification}
}
