package authhttp

import (
	"bytes"
	"html/template"
	"time"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/application/authusecases"
	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"
	"golang_boilerplate_module/internal/shared/infra/http/middleware"

	"github.com/gofiber/fiber/v2"
)

// AuthController translates HTTP requests into auth use case calls.
type AuthController struct {
	register       usecase.UseCase[authusecases.RegisterInput, authusecases.SessionOutput]
	login          usecase.UseCase[authusecases.LoginInput, authusecases.SessionOutput]
	refreshToken   usecase.UseCase[authusecases.RefreshTokenInput, authusecases.TokensOutput]
	logout         usecase.UseCase[authusecases.LogoutInput, usecase.None]
	confirmEmail   usecase.UseCase[authusecases.ConfirmEmailInput, usecase.None]
	forgotPassword usecase.UseCase[authusecases.ForgotPasswordInput, usecase.None]
	resetPassword  usecase.UseCase[authusecases.ResetPasswordInput, usecase.None]
	changePassword usecase.UseCase[authusecases.ChangePasswordInput, usecase.None]
	resendVerify   usecase.UseCase[authusecases.ResendVerificationInput, usecase.None]
	jwt            config.JWTConfig
	origins        originGuard
}

func NewAuthController(
	register usecase.UseCase[authusecases.RegisterInput, authusecases.SessionOutput],
	login usecase.UseCase[authusecases.LoginInput, authusecases.SessionOutput],
	refreshToken usecase.UseCase[authusecases.RefreshTokenInput, authusecases.TokensOutput],
	logout usecase.UseCase[authusecases.LogoutInput, usecase.None],
	confirmEmail usecase.UseCase[authusecases.ConfirmEmailInput, usecase.None],
	forgotPassword usecase.UseCase[authusecases.ForgotPasswordInput, usecase.None],
	resetPassword usecase.UseCase[authusecases.ResetPasswordInput, usecase.None],
	changePassword usecase.UseCase[authusecases.ChangePasswordInput, usecase.None],
	resendVerify usecase.UseCase[authusecases.ResendVerificationInput, usecase.None],
	cfg *config.Config,
) *AuthController {
	return &AuthController{
		register:       register,
		login:          login,
		refreshToken:   refreshToken,
		logout:         logout,
		confirmEmail:   confirmEmail,
		forgotPassword: forgotPassword,
		resetPassword:  resetPassword,
		changePassword: changePassword,
		resendVerify:   resendVerify,
		jwt:            cfg.JWT,
		origins:        newOriginGuard(cfg),
	}
}

// Register handles POST /auth/register.
func (ctrl *AuthController) Register(c *fiber.Ctx) error {
	var req registerRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	out, err := ctrl.register.Execute(c.UserContext(), authusecases.RegisterInput{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
		Client:   clientInfo(c, req.DeviceID),
	})
	if err != nil {
		return err
	}
	if out.PendingVerification {
		return c.Status(fiber.StatusCreated).JSON(pendingVerificationResponse{
			User:    toUserResponse(out.Account),
			Message: "check your email to confirm the account before signing in",
		})
	}
	return ctrl.respondSession(c, fiber.StatusCreated, out)
}

// Login handles POST /auth/login.
func (ctrl *AuthController) Login(c *fiber.Ctx) error {
	var req loginRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	out, err := ctrl.login.Execute(c.UserContext(), authusecases.LoginInput{
		Email:    req.Email,
		Password: req.Password,
		Client:   clientInfo(c, req.DeviceID),
	})
	if err != nil {
		return err
	}
	return ctrl.respondSession(c, fiber.StatusOK, out)
}

// RefreshToken handles POST /auth/refresh. The token comes from the body or,
// in cookie mode, from the refresh_token cookie.
func (ctrl *AuthController) RefreshToken(c *fiber.Ctx) error {
	var req refreshRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}
	refreshToken := req.RefreshToken
	if refreshToken == "" {
		refreshToken = c.Cookies(refreshTokenCookie)
		if refreshToken != "" {
			if err := ctrl.origins.check(c); err != nil {
				return err
			}
		}
	}

	tokens, err := ctrl.refreshToken.Execute(c.UserContext(), authusecases.RefreshTokenInput{
		RefreshToken: refreshToken,
		Client:       clientInfo(c, req.DeviceID),
	})
	if err != nil {
		return err
	}

	if isCookieMode(c) {
		ctrl.setAuthCookies(c, tokens)
		return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "tokens refreshed"})
	}
	return c.Status(fiber.StatusOK).JSON(refreshResponse{TokenPair: toTokenPairResponse(tokens)})
}

// Logout handles POST /auth/logout.
func (ctrl *AuthController) Logout(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return authdomain.MissingUserIdentity()
	}
	if principal.TokenID == "" {
		return authdomain.MissingTokenIdentity()
	}

	if _, err := ctrl.logout.Execute(c.UserContext(), authusecases.LogoutInput{
		UserID:         principal.UserID,
		TokenID:        principal.TokenID,
		TokenExpiresAt: principal.TokenExpiresAt,
	}); err != nil {
		return err
	}

	clearAuthCookies(c)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "logged out successfully"})
}

// ConfirmEmail handles POST /auth/confirm-email. The token comes in the
// body (JSON or form); a query string is ignored, so a GET (a link scanner,
// a prefetch) never confirms an account.
func (ctrl *AuthController) ConfirmEmail(c *fiber.Ctx) error {
	var req confirmEmailRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	if _, err := ctrl.confirmEmail.Execute(c.UserContext(), authusecases.ConfirmEmailInput{Token: req.Token}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "email confirmed"})
}

// ConfirmEmailPage handles GET /auth/confirm-email, the target of the link
// in the email. It changes nothing: it shows a button that POSTs the token.
func (ctrl *AuthController) ConfirmEmailPage(c *fiber.Ctx) error {
	var page bytes.Buffer
	if err := confirmEmailPage.Execute(&page, map[string]string{"Token": c.Query("token")}); err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	c.Set(fiber.HeaderCacheControl, "no-store")
	// The page holds a form and nothing else: no script, no style.
	c.Set(fiber.HeaderContentSecurityPolicy, "default-src 'none'; form-action 'self'; frame-ancestors 'none'")
	return c.Status(fiber.StatusOK).Send(page.Bytes())
}

var confirmEmailPage = template.Must(template.New("confirm").Parse(`<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>Confirm your email</title></head>
<body><form method="post" action="/auth/confirm-email">
<input type="hidden" name="token" value="{{.Token}}">
<button type="submit">Confirm my email</button>
</form></body></html>`))

// ResendVerification handles POST /auth/resend-verification. The answer is
// the same whether or not the email has an account.
func (ctrl *AuthController) ResendVerification(c *fiber.Ctx) error {
	var req forgotPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}
	if _, err := ctrl.resendVerify.Execute(c.UserContext(), authusecases.ResendVerificationInput{Email: req.Email}); err != nil {
		return err
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"message": "if the account exists and is not confirmed, a new link has been sent"})
}

// ForgotPassword handles POST /auth/forgot-password.
func (ctrl *AuthController) ForgotPassword(c *fiber.Ctx) error {
	var req forgotPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	if _, err := ctrl.forgotPassword.Execute(c.UserContext(), authusecases.ForgotPasswordInput{Email: req.Email}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "if the email exists, a reset link has been sent"})
}

// ResetPassword handles POST /auth/reset-password.
func (ctrl *AuthController) ResetPassword(c *fiber.Ctx) error {
	var req resetPasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	if _, err := ctrl.resetPassword.Execute(c.UserContext(), authusecases.ResetPasswordInput{
		Token:       req.Token,
		NewPassword: req.NewPassword,
	}); err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "password reset"})
}

// ChangePassword handles PUT /auth/change-password (authenticated).
func (ctrl *AuthController) ChangePassword(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return authdomain.MissingUserIdentity()
	}

	var req changePasswordRequest
	if err := c.BodyParser(&req); err != nil {
		return authdomain.InvalidRequestBody()
	}

	if _, err := ctrl.changePassword.Execute(c.UserContext(), authusecases.ChangePasswordInput{
		UserID:          principal.UserID,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	}); err != nil {
		return err
	}
	// Every session ended with the change, this one included.
	clearAuthCookies(c)
	return c.Status(fiber.StatusOK).JSON(fiber.Map{"message": "password changed, sign in again"})
}

// respondSession delivers the tokens in cookies (cookie mode) or in the body.
func (ctrl *AuthController) respondSession(c *fiber.Ctx, status int, out authusecases.SessionOutput) error {
	user := toUserResponse(out.Account)
	if isCookieMode(c) {
		ctrl.setAuthCookies(c, out.Tokens)
		return c.Status(status).JSON(fiber.Map{"user": user})
	}
	return c.Status(status).JSON(sessionResponse{User: user, TokenPair: toTokenPairResponse(out.Tokens)})
}

const (
	accessTokenCookie  = "access_token"
	refreshTokenCookie = "refresh_token"
	refreshCookiePath  = "/auth/refresh"
)

// isCookieMode checks if the client asked for cookie-based token delivery.
func isCookieMode(c *fiber.Ctx) bool {
	return c.Get("X-Auth-Mode") == "cookie"
}

// clientInfo identifies the calling device: body field, then X-Device-ID header.
func clientInfo(c *fiber.Ctx, bodyDeviceID string) authusecases.ClientInfo {
	deviceID := bodyDeviceID
	if deviceID == "" {
		deviceID = c.Get("X-Device-ID")
	}
	return authusecases.ClientInfo{DeviceID: deviceID, UserAgent: c.Get("User-Agent"), IPAddress: middleware.ClientIP(c)}
}

func (ctrl *AuthController) setAuthCookies(c *fiber.Ctx, tokens authusecases.TokensOutput) {
	c.Cookie(&fiber.Cookie{
		Name:     accessTokenCookie,
		Value:    tokens.AccessToken,
		Path:     "/",
		MaxAge:   ctrl.jwt.AccessExpiry * 60,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "Lax",
	})
	c.Cookie(&fiber.Cookie{
		Name:     refreshTokenCookie,
		Value:    tokens.RefreshToken,
		Path:     refreshCookiePath,
		MaxAge:   ctrl.jwt.RefreshExpiry * 24 * 60 * 60,
		HTTPOnly: true,
		Secure:   true,
		SameSite: "Lax",
	})
}

func clearAuthCookies(c *fiber.Ctx) {
	for name, path := range map[string]string{accessTokenCookie: "/", refreshTokenCookie: refreshCookiePath} {
		c.Cookie(&fiber.Cookie{
			Name:     name,
			Value:    "",
			Path:     path,
			MaxAge:   0,
			Expires:  time.Now().Add(-1 * time.Hour),
			HTTPOnly: true,
			Secure:   true,
			SameSite: "Lax",
		})
	}
}
