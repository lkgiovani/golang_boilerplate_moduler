package authusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/modules/security/securitycontract"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

// RefreshTokenInput holds the data required to rotate a refresh token.
type RefreshTokenInput struct {
	RefreshToken string
	Client       ClientInfo
}

// RefreshTokenUseCase exchanges a refresh token for a new pair. Each token
// can be exchanged once; a replay revokes the whole family.
type RefreshTokenUseCase struct {
	accounts      userscontract.Accounts
	blocks        securitycontract.BlockChecker
	reporter      securitycontract.ActivityReporter
	tokens        authprovider.TokenProvider
	refreshTokens authrepo.RefreshTokenRepository
	sessions      sessionIssuer
	revoker       sessionRevoker
	policy        Policy
	tx            providers.TxManager
	logger        providers.LoggerProvider
}

func NewRefreshTokenUseCase(
	accounts userscontract.Accounts,
	blocks securitycontract.BlockChecker,
	reporter securitycontract.ActivityReporter,
	tokens authprovider.TokenProvider,
	blacklist authprovider.TokenBlacklist,
	refreshTokens authrepo.RefreshTokenRepository,
	policy Policy,
	tx providers.TxManager,
	logger providers.LoggerProvider,
) usecase.UseCase[RefreshTokenInput, TokensOutput] {
	return &RefreshTokenUseCase{
		accounts:      accounts,
		blocks:        blocks,
		reporter:      reporter,
		tokens:        tokens,
		refreshTokens: refreshTokens,
		sessions:      sessionIssuer{tokens: tokens, refreshTokens: refreshTokens},
		revoker:       sessionRevoker{tokens: tokens, blacklist: blacklist, refreshTokens: refreshTokens},
		policy:        policy,
		tx:            tx,
		logger:        logger,
	}
}

func (uc *RefreshTokenUseCase) Execute(ctx context.Context, input RefreshTokenInput) (TokensOutput, error) {
	if input.RefreshToken == "" {
		return TokensOutput{}, authdomain.MissingRefreshToken()
	}
	claims, err := uc.tokens.ValidateRefreshToken(input.RefreshToken)
	if err != nil {
		return TokensOutput{}, authdomain.InvalidRefreshToken()
	}

	var (
		out    TokensOutput
		replay *replayedToken
	)
	now := time.Now()

	// The stored token is locked for the whole exchange, so of N concurrent
	// requests with the same token exactly one rotates it.
	err = uc.tx.WithinTx(ctx, func(ctx context.Context) error {
		stored, err := uc.refreshTokens.LockByTokenHash(ctx, authdomain.HashToken(input.RefreshToken))
		if errs.IsNotFound(err) {
			return authdomain.RefreshTokenNotFound()
		}
		if err != nil {
			return err
		}

		if err := stored.Consume(now); err != nil {
			if !stored.ReplayDetected() {
				return err
			}
			// Theft: condemn the family. Returning nil commits the revocation;
			// the rejection is reported after the transaction.
			replay = &replayedToken{userID: stored.UserID(), familyID: stored.FamilyID().String()}
			return uc.refreshTokens.RevokeFamily(ctx, stored.FamilyID(), now)
		}

		account, err := uc.accounts.Get(ctx, claims.UserID)
		if errs.IsNotFound(err) {
			return authdomain.UserNotFoundForAuth()
		}
		if err != nil {
			return err
		}
		// A disabled account keeps no session: its refresh tokens die here
		// instead of rotating forever.
		if !account.Active {
			return authdomain.AccountDisabled()
		}
		if uc.policy.RequireEmailVerification && !account.EmailVerified {
			return authdomain.EmailNotVerified()
		}
		if err := ensureNotBlocked(ctx, uc.blocks, account.ID); err != nil {
			return err
		}

		if err := uc.refreshTokens.Save(ctx, stored); err != nil {
			return authdomain.FailedToRotateToken()
		}
		out, err = uc.sessions.issue(ctx, account, input.Client, stored, now)
		return err
	})
	if err != nil {
		return TokensOutput{}, err
	}

	if replay != nil {
		// The thief may already hold an access token of the family: reject
		// every access token issued so far. Other devices refresh again.
		if err := uc.revoker.revokeAccessTokens(ctx, replay.userID, now); err != nil {
			uc.logger.WithContext(ctx).Error("failed to revoke access tokens after a refresh token replay", "userId", replay.userID)
		}
		uc.reportReplay(ctx, replay, input.Client)
		return TokensOutput{}, authdomain.TokenReuseDetected()
	}
	return out, nil
}

type replayedToken struct {
	userID   int64
	familyID string
}

func (uc *RefreshTokenUseCase) reportReplay(ctx context.Context, replay *replayedToken, client ClientInfo) {
	log := uc.logger.WithContext(ctx)
	log.Warn("refresh token replay detected, family revoked", "userId", replay.userID, "familyId", replay.familyID)

	activity := securitycontract.Activity{
		UserID:   replay.userID,
		Type:     securitycontract.ActivityUnauthorizedAccess,
		Severity: securitycontract.SeverityCritical,
		Endpoint: "auth.refresh_token",
	}
	if client.IPAddress != "" {
		activity.IPAddress = &client.IPAddress
	}
	if client.UserAgent != "" {
		activity.UserAgent = &client.UserAgent
	}
	if account, err := uc.accounts.Get(ctx, replay.userID); err == nil {
		activity.UserIsAdmin = account.Admin
	}
	if err := uc.reporter.Report(ctx, activity); err != nil {
		log.Warn("failed to report refresh token replay", "userId", replay.userID, "error", err.Error())
	}
}
