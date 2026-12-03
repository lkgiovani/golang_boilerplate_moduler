package authpersistence

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GORMVerificationTokenRepository implements authrepo.VerificationTokenRepository using GORM.
type GORMVerificationTokenRepository struct {
	db *gorm.DB
}

func NewGORMVerificationTokenRepository(db *gorm.DB) authrepo.VerificationTokenRepository {
	return &GORMVerificationTokenRepository{db: db}
}

const verificationRepo = "verification_token_repository"

func (r *GORMVerificationTokenRepository) AddEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.AddEmailToken")
	defer end(&err)

	if dbErr := persistence.Conn(ctx, r.db).Create(emailTokenToModel(token)).Error; dbErr != nil {
		return wrapInternal(dbErr, verificationRepo, "AddEmailToken")
	}
	return nil
}

func (r *GORMVerificationTokenRepository) LockEmailToken(ctx context.Context, tokenHash string) (found *authdomain.EmailVerificationToken, err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.LockEmailToken")
	defer end(&err)

	var model emailVerificationTokenModel
	dbErr := persistence.Conn(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("token_hash = ?", tokenHash).
		First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, authdomain.EmailVerificationTokenNotFound()
	}
	if dbErr != nil {
		return nil, wrapInternal(dbErr, verificationRepo, "LockEmailToken")
	}
	return emailTokenToDomain(&model), nil
}

func (r *GORMVerificationTokenRepository) SaveEmailToken(ctx context.Context, token *authdomain.EmailVerificationToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.SaveEmailToken")
	defer end(&err)

	model := emailTokenToModel(token)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return wrapInternal(result.Error, verificationRepo, "SaveEmailToken")
	}
	if result.RowsAffected == 0 {
		return authdomain.EmailVerificationTokenNotFound()
	}
	return nil
}

func (r *GORMVerificationTokenRepository) AddPasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.AddPasswordResetToken")
	defer end(&err)

	if dbErr := persistence.Conn(ctx, r.db).Create(resetTokenToModel(token)).Error; dbErr != nil {
		return wrapInternal(dbErr, verificationRepo, "AddPasswordResetToken")
	}
	return nil
}

func (r *GORMVerificationTokenRepository) LockPasswordResetToken(ctx context.Context, tokenHash string) (found *authdomain.PasswordResetToken, err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.LockPasswordResetToken")
	defer end(&err)

	var model passwordResetTokenModel
	dbErr := persistence.Conn(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("token_hash = ?", tokenHash).
		First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, authdomain.PasswordResetTokenNotFound()
	}
	if dbErr != nil {
		return nil, wrapInternal(dbErr, verificationRepo, "LockPasswordResetToken")
	}
	return resetTokenToDomain(&model), nil
}

func (r *GORMVerificationTokenRepository) SavePasswordResetToken(ctx context.Context, token *authdomain.PasswordResetToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.SavePasswordResetToken")
	defer end(&err)

	model := resetTokenToModel(token)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return wrapInternal(result.Error, verificationRepo, "SavePasswordResetToken")
	}
	if result.RowsAffected == 0 {
		return authdomain.PasswordResetTokenNotFound()
	}
	return nil
}

func (r *GORMVerificationTokenRepository) InvalidateEmailTokens(ctx context.Context, userID int64, at time.Time) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.InvalidateEmailTokens")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&emailVerificationTokenModel{}).
		Where("user_id = ? AND used = FALSE", userID).
		Update("used", true).Error
	if dbErr != nil {
		return wrapInternal(dbErr, verificationRepo, "InvalidateEmailTokens")
	}
	return nil
}

func (r *GORMVerificationTokenRepository) InvalidatePasswordResetTokens(ctx context.Context, userID int64, at time.Time) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.VerificationTokenRepository.InvalidatePasswordResetTokens")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&passwordResetTokenModel{}).
		Where("user_id = ? AND used = FALSE", userID).
		Updates(map[string]any{"used": true, "used_at": at}).Error
	if dbErr != nil {
		return wrapInternal(dbErr, verificationRepo, "InvalidatePasswordResetTokens")
	}
	return nil
}
