package authusecases_test

import (
	"context"
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/auth/application/authusecases"
	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers/providerstest"
)

type harness struct {
	accounts      *fakeAccounts
	tokens        *fakeTokens
	blacklist     *fakeBlacklist
	refreshTokens *fakeRefreshTokens
	verifications *fakeVerifications
	mailer        *fakeMailer
	policy        authusecases.Policy
}

func newHarness(accounts ...userscontract.Account) *harness {
	return &harness{
		accounts:      newFakeAccounts(accounts...),
		tokens:        newFakeTokens(),
		blacklist:     newFakeBlacklist(),
		refreshTokens: newFakeRefreshTokens(),
		verifications: newFakeVerifications(),
		mailer:        &fakeMailer{},
		policy:        authusecases.Policy{RequireEmailVerification: true},
	}
}

func (h *harness) authenticate(token string) (authdomain.TokenClaims, error) {
	uc := authusecases.NewAuthenticateUseCase(h.tokens, h.blacklist, openBlocks{}, h.accounts)
	return uc.Execute(context.Background(), authusecases.AuthenticateInput{AccessToken: token})
}

func (h *harness) login(email, password string) (authusecases.SessionOutput, error) {
	uc := authusecases.NewLoginUseCase(h.accounts, openBlocks{}, h.tokens, h.refreshTokens, h.policy, providerstest.NopLogger{})
	return uc.Execute(context.Background(), authusecases.LoginInput{Email: email, Password: password})
}

func (h *harness) refresh(token string) (authusecases.TokensOutput, error) {
	uc := authusecases.NewRefreshTokenUseCase(h.accounts, openBlocks{}, nopReporter{}, h.tokens, h.blacklist, h.refreshTokens, h.policy, providerstest.InlineTx{}, providerstest.NopLogger{})
	return uc.Execute(context.Background(), authusecases.RefreshTokenInput{RefreshToken: token})
}

var verifiedAna = userscontract.Account{ID: 1, Name: "Ana", Email: "ana@example.com", Active: true, EmailVerified: true}

// --- Authenticate: rights come from the account, not from the token -------

func TestAuthenticate_AdminFlagComesFromTheAccount(t *testing.T) {
	h := newHarness(verifiedAna)
	session, err := h.login("ana@example.com", "right-password")
	if err != nil {
		t.Fatal(err)
	}

	// Forge the token claims: admin=true. The account says otherwise.
	claims := h.tokens.access[session.Tokens.AccessToken]
	claims.Admin = true
	h.tokens.access[session.Tokens.AccessToken] = claims

	got, err := h.authenticate(session.Tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if got.Admin {
		t.Fatal("the admin flag of the token must not be trusted")
	}

	h.accounts.rows[1].Admin = true
	if got, _ := h.authenticate(session.Tokens.AccessToken); !got.Admin {
		t.Fatal("a promotion must take effect without a new token")
	}
}

func TestAuthenticate_DisabledAccountLosesAccess(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")

	h.accounts.rows[1].Active = false
	if _, err := h.authenticate(session.Tokens.AccessToken); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("a disabled account must not authenticate, got %v", err)
	}
	if _, err := h.refresh(session.Tokens.RefreshToken); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("a disabled account must not refresh, got %v", err)
	}
}

func TestAuthenticate_DeletedAccountLosesAccess(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")
	delete(h.accounts.rows, 1)
	if _, err := h.authenticate(session.Tokens.AccessToken); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("a deleted account must not authenticate, got %v", err)
	}
}

func TestAuthenticate_UserRevocationRejectsOlderTokens(t *testing.T) {
	h := newHarness(verifiedAna)
	base := time.Unix(1_700_000_000, 0)
	h.tokens.now = func() time.Time { return base }
	old, _ := h.login("ana@example.com", "right-password")

	h.blacklist.users[1] = base.Add(time.Second)
	if _, err := h.authenticate(old.Tokens.AccessToken); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("a token issued before the revocation must be rejected, got %v", err)
	}

	h.tokens.now = func() time.Time { return base.Add(2 * time.Second) }
	fresh, _ := h.login("ana@example.com", "right-password")
	if _, err := h.authenticate(fresh.Tokens.AccessToken); err != nil {
		t.Fatalf("a token issued after the revocation must work: %v", err)
	}
}

func TestAuthenticate_BlacklistFailureFailsClosed(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")
	h.blacklist.err = errs.Errorf(errs.EUNAVAILABLE, "redis down")
	if _, err := h.authenticate(session.Tokens.AccessToken); err == nil {
		t.Fatal("authentication must fail when revocations cannot be checked")
	}
}

// --- Email verification policy --------------------------------------------

func TestRegister_NoSessionUntilEmailConfirmed(t *testing.T) {
	h := newHarness()
	uc := authusecases.NewRegisterUseCase(h.accounts, h.tokens, h.refreshTokens, h.verifications, h.mailer, providerstest.InlineTx{}, providerstest.InlineRunner{}, h.policy)

	out, err := uc.Execute(context.Background(), authusecases.RegisterInput{Name: "Bia", Email: "bia@example.com", Password: "pw-12345678"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.PendingVerification || out.Tokens.AccessToken != "" || h.tokens.issued != 0 || len(h.refreshTokens.rows) != 0 {
		t.Fatalf("registration must not open a session before the email is confirmed: %+v", out)
	}
	if len(h.mailer.confirmations) != 1 {
		t.Fatal("the confirmation email must be sent")
	}
	raw := h.mailer.confirmations[0]
	if _, stored := h.verifications.email[raw]; stored {
		t.Fatal("the raw confirmation token must not be stored")
	}
	if _, stored := h.verifications.email[authdomain.HashToken(raw)]; !stored {
		t.Fatal("the confirmation token must be stored by its digest")
	}

	if _, err := h.login("bia@example.com", "pw-12345678"); errs.ErrorCode(err) != errs.EFORBIDDEN {
		t.Fatalf("login before confirmation must be refused with 403, got %v", err)
	}

	confirm := authusecases.NewConfirmEmailUseCase(h.verifications, h.accounts, providerstest.InlineTx{})
	if _, err := confirm.Execute(context.Background(), authusecases.ConfirmEmailInput{Token: raw}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.login("bia@example.com", "pw-12345678"); err != nil {
		t.Fatalf("login after confirmation: %v", err)
	}
}

func TestRegister_SessionWhenVerificationNotRequired(t *testing.T) {
	h := newHarness()
	h.policy.RequireEmailVerification = false
	uc := authusecases.NewRegisterUseCase(h.accounts, h.tokens, h.refreshTokens, h.verifications, h.mailer, providerstest.InlineTx{}, providerstest.InlineRunner{}, h.policy)

	out, err := uc.Execute(context.Background(), authusecases.RegisterInput{Name: "Bia", Email: "bia@example.com", Password: "pw-12345678"})
	if err != nil || out.PendingVerification || out.Tokens.AccessToken == "" {
		t.Fatalf("with the policy off, registration opens a session: %+v (%v)", out, err)
	}
}

// --- Credential changes end every session --------------------------------

func TestResetPassword_RevokesSessionsAndOtherResetTokens(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")

	forgot := authusecases.NewForgotPasswordUseCase(h.accounts, h.verifications, h.mailer, providerstest.InlineRunner{})
	if _, err := forgot.Execute(context.Background(), authusecases.ForgotPasswordInput{Email: "ana@example.com"}); err != nil {
		t.Fatal(err)
	}
	raw := h.mailer.resets[0]
	if _, stored := h.verifications.reset[raw]; stored {
		t.Fatal("the raw reset token must not be stored")
	}

	reset := authusecases.NewResetPasswordUseCase(h.verifications, h.accounts, h.tokens, h.blacklist, h.refreshTokens, providerstest.InlineTx{}, providerstest.NopLogger{})
	if _, err := reset.Execute(context.Background(), authusecases.ResetPasswordInput{Token: raw, NewPassword: "new-password-1"}); err != nil {
		t.Fatal(err)
	}

	if h.refreshTokens.revokedUsers[1] != 1 {
		t.Error("every refresh token of the user must be revoked")
	}
	if h.verifications.invalidatedResets[1] != 1 {
		t.Error("the other pending reset tokens must be spent")
	}
	if _, revoked := h.blacklist.users[1]; !revoked {
		t.Error("the access tokens issued before the reset must be revoked")
	}
	if _, err := reset.Execute(context.Background(), authusecases.ResetPasswordInput{Token: raw, NewPassword: "again-password"}); err == nil {
		t.Error("a reset token must work once")
	}
	_ = session
}

func TestChangePassword_RevokesSessions(t *testing.T) {
	h := newHarness(verifiedAna)
	uc := authusecases.NewChangePasswordUseCase(h.accounts, h.verifications, h.tokens, h.blacklist, h.refreshTokens, providerstest.InlineTx{}, providerstest.NopLogger{})

	if _, err := uc.Execute(context.Background(), authusecases.ChangePasswordInput{UserID: 1, CurrentPassword: "wrong", NewPassword: "new-password-1"}); err == nil {
		t.Fatal("wrong current password must fail")
	}
	if h.refreshTokens.revokedUsers[1] != 0 {
		t.Fatal("a failed change must not revoke anything")
	}

	if _, err := uc.Execute(context.Background(), authusecases.ChangePasswordInput{UserID: 1, CurrentPassword: "right-password", NewPassword: "new-password-1"}); err != nil {
		t.Fatal(err)
	}
	if h.refreshTokens.revokedUsers[1] != 1 || h.verifications.invalidatedResets[1] != 1 {
		t.Error("a password change must revoke refresh tokens and pending reset tokens")
	}
	if _, revoked := h.blacklist.users[1]; !revoked {
		t.Error("a password change must revoke the access tokens")
	}
}

func TestLogout_RevokesEveryAccessToken(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")
	claims := h.tokens.access[session.Tokens.AccessToken]

	uc := authusecases.NewLogoutUseCase(h.tokens, h.blacklist, h.refreshTokens)
	if _, err := uc.Execute(context.Background(), authusecases.LogoutInput{UserID: 1, TokenID: claims.TokenID, TokenExpiresAt: claims.ExpiresAt}); err != nil {
		t.Fatal(err)
	}
	if !h.blacklist.tokens[claims.TokenID] || h.refreshTokens.revokedUsers[1] != 1 {
		t.Fatal("logout must revoke the current token and the refresh tokens")
	}
	if _, revoked := h.blacklist.users[1]; !revoked {
		t.Fatal("logout must revoke the access tokens of the other devices")
	}
}

// --- Enumeration ----------------------------------------------------------

func TestForgotPassword_SameAnswerForUnknownEmail(t *testing.T) {
	h := newHarness(verifiedAna)
	uc := authusecases.NewForgotPasswordUseCase(h.accounts, h.verifications, h.mailer, providerstest.InlineRunner{})

	_, known := uc.Execute(context.Background(), authusecases.ForgotPasswordInput{Email: "ana@example.com"})
	_, unknown := uc.Execute(context.Background(), authusecases.ForgotPasswordInput{Email: "ghost@example.com"})
	if known != nil || unknown != nil {
		t.Fatalf("both answers must be success: known=%v unknown=%v", known, unknown)
	}
	if len(h.mailer.resets) != 1 {
		t.Fatalf("only the existing account gets an email, got %d", len(h.mailer.resets))
	}
}

func TestResendVerification(t *testing.T) {
	unverified := userscontract.Account{ID: 2, Name: "Bia", Email: "bia@example.com", Active: true}
	h := newHarness(verifiedAna, unverified)
	uc := authusecases.NewResendVerificationUseCase(h.accounts, h.verifications, h.mailer, providerstest.InlineTx{}, providerstest.InlineRunner{})

	for _, email := range []string{"bia@example.com", "ana@example.com", "ghost@example.com"} {
		if _, err := uc.Execute(context.Background(), authusecases.ResendVerificationInput{Email: email}); err != nil {
			t.Fatalf("%s: the answer must not depend on the account: %v", email, err)
		}
	}
	if len(h.mailer.confirmations) != 1 {
		t.Fatalf("only the unverified account gets a link, got %d", len(h.mailer.confirmations))
	}
	if h.verifications.invalidatedEmailToks[2] != 1 {
		t.Fatal("previous confirmation links must be spent")
	}
}

// --- Refresh replay -------------------------------------------------------

func TestRefresh_ReplayRevokesAccessTokens(t *testing.T) {
	h := newHarness(verifiedAna)
	session, _ := h.login("ana@example.com", "right-password")

	if _, err := h.refresh(session.Tokens.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := h.refresh(session.Tokens.RefreshToken); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("a replayed refresh token must be refused, got %v", err)
	}
	if h.refreshTokens.revokedFamily != 1 {
		t.Fatal("the family must be revoked")
	}
	if _, revoked := h.blacklist.users[1]; !revoked {
		t.Fatal("the access tokens must be revoked on replay")
	}
}
