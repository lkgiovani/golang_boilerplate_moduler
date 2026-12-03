package authproviders

import (
	"context"
	"net/url"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// EmailVerificationMailer implements authprovider.VerificationMailer: it
// builds the links and picks the templates, then hands off to the shared
// email provider. Links point at FRONTEND_URL (APP_BASE_URL by default),
// never at the Host of the request.
type EmailVerificationMailer struct {
	email   providers.EmailProvider
	baseURL string
}

func NewEmailVerificationMailer(email providers.EmailProvider, cfg *config.Config) authprovider.VerificationMailer {
	return &EmailVerificationMailer{email: email, baseURL: cfg.App.FrontendURL}
}

func (m *EmailVerificationMailer) link(path, token string) string {
	return m.baseURL + path + "?token=" + url.QueryEscape(token)
}

func (m *EmailVerificationMailer) SendEmailConfirmation(ctx context.Context, to authprovider.Recipient, token string) error {
	return m.email.Send(ctx, providers.EmailMessage{
		To:           to.Email,
		Subject:      "Confirm your email",
		TemplateName: "confirmation",
		Data: map[string]any{
			"Name":       to.Name,
			"ConfirmURL": m.link("/auth/confirm-email", token),
		},
	})
}

func (m *EmailVerificationMailer) SendPasswordReset(ctx context.Context, to authprovider.Recipient, token string) error {
	return m.email.Send(ctx, providers.EmailMessage{
		To:           to.Email,
		Subject:      "Reset your password",
		TemplateName: "reset_password",
		Data: map[string]any{
			"Name":     to.Name,
			"ResetURL": m.link("/auth/reset-password", token),
		},
	})
}
