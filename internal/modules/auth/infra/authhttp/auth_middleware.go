package authhttp

import (
	"strings"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/application/authusecases"
	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

// AuthMiddleware implements httpauth.Authenticator. It only extracts the
// token (Authorization header or cookie) and attaches the principal; the
// decision of who is authenticated belongs to the Authenticate use case.
type AuthMiddleware struct {
	authenticate usecase.UseCase[authusecases.AuthenticateInput, authdomain.TokenClaims]
	origins      originGuard
}

var _ httpauth.Authenticator = (*AuthMiddleware)(nil)

func NewAuthMiddleware(authenticate usecase.UseCase[authusecases.AuthenticateInput, authdomain.TokenClaims], cfg *config.Config) *AuthMiddleware {
	return &AuthMiddleware{authenticate: authenticate, origins: newOriginGuard(cfg)}
}

// Required rejects requests without a valid, non-revoked token.
func (m *AuthMiddleware) Required() fiber.Handler {
	return func(c *fiber.Ctx) error {
		token, fromCookie := extractToken(c)
		if fromCookie {
			if err := m.origins.check(c); err != nil {
				return err
			}
		}
		claims, err := m.authenticate.Execute(c.UserContext(), authusecases.AuthenticateInput{AccessToken: token})
		if err != nil {
			return err
		}
		httpauth.SetPrincipal(c, principalFrom(claims))
		return c.Next()
	}
}

// Optional attaches the principal when a valid token is present and lets
// every other request through anonymously.
func (m *AuthMiddleware) Optional() fiber.Handler {
	return func(c *fiber.Ctx) error {
		token, fromCookie := extractToken(c)
		if token == "" || (fromCookie && m.origins.check(c) != nil) {
			return c.Next()
		}
		if claims, err := m.authenticate.Execute(c.UserContext(), authusecases.AuthenticateInput{AccessToken: token}); err == nil {
			httpauth.SetPrincipal(c, principalFrom(claims))
		}
		return c.Next()
	}
}

func principalFrom(claims authdomain.TokenClaims) httpauth.Principal {
	return httpauth.Principal{
		UserID:         claims.UserID,
		Email:          claims.Email,
		Admin:          claims.Admin,
		TokenID:        claims.TokenID,
		TokenExpiresAt: claims.ExpiresAt,
	}
}

// extractToken reads the JWT from the Authorization header (Bearer scheme),
// falling back to the access_token cookie. fromCookie tells which one it was.
func extractToken(c *fiber.Ctx) (token string, fromCookie bool) {
	if auth := c.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimPrefix(auth, "Bearer "), false
	}
	token = c.Cookies(accessTokenCookie)
	return token, token != ""
}
