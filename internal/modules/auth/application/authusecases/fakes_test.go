package authusecases_test

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/modules/users/usersdomain"

	"github.com/google/uuid"
)

const accessLifetime = 15 * time.Minute

// fakeAccounts holds accounts in memory; the password of every account is
// its "password" entry.
type fakeAccounts struct {
	rows      map[int64]*userscontract.Account
	passwords map[int64]string
	changes   int
}

func newFakeAccounts(accounts ...userscontract.Account) *fakeAccounts {
	f := &fakeAccounts{rows: map[int64]*userscontract.Account{}, passwords: map[int64]string{}}
	for i := range accounts {
		account := accounts[i]
		f.rows[account.ID] = &account
		f.passwords[account.ID] = "right-password"
	}
	return f
}

func (f *fakeAccounts) Register(_ context.Context, in userscontract.RegisterInput) (userscontract.Account, error) {
	id := int64(len(f.rows) + 1)
	account := userscontract.Account{ID: id, Name: in.Name, Email: in.Email, Active: true}
	f.rows[id] = &account
	f.passwords[id] = in.Password
	return account, nil
}

func (f *fakeAccounts) Authenticate(_ context.Context, email, password string) (userscontract.Account, error) {
	for id, account := range f.rows {
		if account.Email == email && f.passwords[id] == password {
			if !account.Active {
				return userscontract.Account{}, usersdomain.AccountDisabled()
			}
			return *account, nil
		}
	}
	return userscontract.Account{}, usersdomain.InvalidCredentials()
}

func (f *fakeAccounts) Get(_ context.Context, id int64) (userscontract.Account, error) {
	if account, ok := f.rows[id]; ok {
		return *account, nil
	}
	return userscontract.Account{}, usersdomain.UserNotFound()
}

func (f *fakeAccounts) GetByEmail(_ context.Context, email string) (userscontract.Account, error) {
	for _, account := range f.rows {
		if account.Email == email {
			return *account, nil
		}
	}
	return userscontract.Account{}, usersdomain.UserNotFound()
}

func (f *fakeAccounts) ConfirmEmail(_ context.Context, id int64) error {
	f.rows[id].EmailVerified = true
	return nil
}

func (f *fakeAccounts) ChangePassword(_ context.Context, id int64, current, next string) error {
	if f.passwords[id] != current {
		return usersdomain.CurrentPasswordIncorrect()
	}
	f.passwords[id] = next
	f.changes++
	return nil
}

func (f *fakeAccounts) ResetPassword(_ context.Context, id int64, next string) error {
	f.passwords[id] = next
	f.changes++
	return nil
}

func (f *fakeAccounts) RecordAccess(context.Context, int64, time.Time) error { return nil }

// fakeTokens signs "tokens" that are just lookup keys into a table.
type fakeTokens struct {
	access  map[string]authdomain.TokenClaims
	refresh map[string]authdomain.RefreshClaims
	issued  int
	now     func() time.Time
}

func newFakeTokens() *fakeTokens {
	return &fakeTokens{access: map[string]authdomain.TokenClaims{}, refresh: map[string]authdomain.RefreshClaims{}, now: time.Now}
}

func (f *fakeTokens) Issue(claims authdomain.TokenClaims) (*authdomain.IssuedTokens, error) {
	f.issued++
	now := f.now()
	claims.TokenID = uuid.NewString()
	claims.IssuedAt = now
	claims.ExpiresAt = now.Add(accessLifetime)
	accessToken := "access-" + claims.TokenID
	f.access[accessToken] = claims

	refreshID := uuid.NewString()
	refreshToken := "refresh-" + refreshID
	f.refresh[refreshToken] = authdomain.RefreshClaims{UserID: claims.UserID, TokenID: refreshID}
	return &authdomain.IssuedTokens{
		AccessToken: accessToken, AccessExpiresIn: accessLifetime,
		RefreshToken: refreshToken, RefreshTokenID: refreshID, RefreshExpiresAt: now.Add(24 * time.Hour),
	}, nil
}

func (f *fakeTokens) ValidateAccessToken(token string) (*authdomain.TokenClaims, error) {
	claims, ok := f.access[token]
	if !ok {
		return nil, errors.New("invalid")
	}
	return &claims, nil
}

func (f *fakeTokens) ValidateRefreshToken(token string) (*authdomain.RefreshClaims, error) {
	claims, ok := f.refresh[token]
	if !ok {
		return nil, errors.New("invalid")
	}
	return &claims, nil
}

func (f *fakeTokens) AccessTokenLifetime() time.Duration { return accessLifetime }

type fakeBlacklist struct {
	tokens map[string]bool
	users  map[int64]time.Time
	err    error
}

func newFakeBlacklist() *fakeBlacklist {
	return &fakeBlacklist{tokens: map[string]bool{}, users: map[int64]time.Time{}}
}

func (f *fakeBlacklist) Revoke(_ context.Context, tokenID string, _ time.Duration) error {
	f.tokens[tokenID] = true
	return f.err
}
func (f *fakeBlacklist) IsRevoked(_ context.Context, tokenID string) (bool, error) {
	return f.tokens[tokenID], f.err
}
func (f *fakeBlacklist) RevokeUser(_ context.Context, userID int64, at time.Time, _ time.Duration) error {
	if f.err != nil {
		return f.err
	}
	f.users[userID] = at
	return nil
}
func (f *fakeBlacklist) UserRevokedBefore(_ context.Context, userID int64) (time.Time, bool, error) {
	at, ok := f.users[userID]
	return at, ok, f.err
}

type fakeRefreshTokens struct {
	rows          map[string]*authdomain.RefreshToken
	revokedUsers  map[int64]int
	revokedFamily int
}

func newFakeRefreshTokens() *fakeRefreshTokens {
	return &fakeRefreshTokens{rows: map[string]*authdomain.RefreshToken{}, revokedUsers: map[int64]int{}}
}

func (f *fakeRefreshTokens) Add(_ context.Context, token *authdomain.RefreshToken) error {
	f.rows[token.Snapshot().TokenHash] = token
	return nil
}
func (f *fakeRefreshTokens) Save(_ context.Context, token *authdomain.RefreshToken) error {
	f.rows[token.Snapshot().TokenHash] = token
	return nil
}
func (f *fakeRefreshTokens) LockByTokenHash(_ context.Context, hash string) (*authdomain.RefreshToken, error) {
	token, ok := f.rows[hash]
	if !ok {
		return nil, authdomain.RefreshTokenNotFound()
	}
	return authdomain.RestoreRefreshToken(token.Snapshot()), nil
}
func (f *fakeRefreshTokens) RevokeFamily(context.Context, uuid.UUID, time.Time) error {
	f.revokedFamily++
	return nil
}
func (f *fakeRefreshTokens) RevokeAllForUser(_ context.Context, userID int64, _ time.Time) error {
	f.revokedUsers[userID]++
	return nil
}

type fakeVerifications struct {
	email                map[string]*authdomain.EmailVerificationToken
	reset                map[string]*authdomain.PasswordResetToken
	invalidatedResets    map[int64]int
	invalidatedEmailToks map[int64]int
}

func newFakeVerifications() *fakeVerifications {
	return &fakeVerifications{
		email: map[string]*authdomain.EmailVerificationToken{}, reset: map[string]*authdomain.PasswordResetToken{},
		invalidatedResets: map[int64]int{}, invalidatedEmailToks: map[int64]int{},
	}
}

func (f *fakeVerifications) AddEmailToken(_ context.Context, t *authdomain.EmailVerificationToken) error {
	f.email[t.Snapshot().TokenHash] = t
	return nil
}
func (f *fakeVerifications) LockEmailToken(_ context.Context, hash string) (*authdomain.EmailVerificationToken, error) {
	if t, ok := f.email[hash]; ok {
		return t, nil
	}
	return nil, authdomain.EmailVerificationTokenNotFound()
}
func (f *fakeVerifications) SaveEmailToken(_ context.Context, t *authdomain.EmailVerificationToken) error {
	f.email[t.Snapshot().TokenHash] = t
	return nil
}
func (f *fakeVerifications) InvalidateEmailTokens(_ context.Context, userID int64, _ time.Time) error {
	f.invalidatedEmailToks[userID]++
	return nil
}
func (f *fakeVerifications) AddPasswordResetToken(_ context.Context, t *authdomain.PasswordResetToken) error {
	f.reset[t.Snapshot().TokenHash] = t
	return nil
}
func (f *fakeVerifications) LockPasswordResetToken(_ context.Context, hash string) (*authdomain.PasswordResetToken, error) {
	if t, ok := f.reset[hash]; ok {
		return t, nil
	}
	return nil, authdomain.PasswordResetTokenNotFound()
}
func (f *fakeVerifications) SavePasswordResetToken(_ context.Context, t *authdomain.PasswordResetToken) error {
	f.reset[t.Snapshot().TokenHash] = t
	return nil
}
func (f *fakeVerifications) InvalidatePasswordResetTokens(_ context.Context, userID int64, _ time.Time) error {
	f.invalidatedResets[userID]++
	return nil
}

// fakeMailer records the raw tokens it was asked to send.
type fakeMailer struct {
	confirmations []string
	resets        []string
}

func (f *fakeMailer) SendEmailConfirmation(_ context.Context, _ authprovider.Recipient, token string) error {
	f.confirmations = append(f.confirmations, token)
	return nil
}
func (f *fakeMailer) SendPasswordReset(_ context.Context, _ authprovider.Recipient, token string) error {
	f.resets = append(f.resets, token)
	return nil
}

type openBlocks struct{}

func (openBlocks) IsBlocked(context.Context, int64) (securitycontract.BlockStatus, error) {
	return securitycontract.BlockStatus{}, nil
}

type nopReporter struct{}

func (nopReporter) Report(context.Context, securitycontract.Activity) error { return nil }
