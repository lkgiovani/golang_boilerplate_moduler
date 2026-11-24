package authproviders

import (
	"context"
	"fmt"

	"golang_boilerplate_module/internal/config"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// EmailVerificationMailer implements authprovider.VerificationMailer: it
// builds the links and picks the templates, then hands off to the shared
// email provider.
type EmailVerificationMailer struct {
	email   providers.EmailProvider
	baseURL string
}

func NewEmailVerificationMailer(email providers.EmailProvider, cfg *config.Config) authprovider.VerificationMailer {
	return &EmailVerificationMailer{email: email, baseURL: cfg.App.BaseURL}
}

func (m *EmailVerificationMailer) SendEmailConfirmation(ctx context.Context, to authprovider.Recipient, token string) error {
	return m.email.Send(ctx, providers.EmailMessage{
		To:           to.Email,
		Subject:      "Confirm your email",
		TemplateName: "confirmation",
		Data: map[string]any{
			"Name":       to.Name,
			"ConfirmURL": fmt.Sprintf("%s/auth/confirm-email?token=%s", m.baseURL, token),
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
			"ResetURL": fmt.Sprintf("%s/auth/reset-password?token=%s", m.baseURL, token),
		},
	})
}
