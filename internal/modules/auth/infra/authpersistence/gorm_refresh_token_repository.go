package authpersistence

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/auth/authdomain/authrepo"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GORMRefreshTokenRepository implements authrepo.RefreshTokenRepository using GORM.
type GORMRefreshTokenRepository struct {
	db *gorm.DB
}

func NewGORMRefreshTokenRepository(db *gorm.DB) authrepo.RefreshTokenRepository {
	return &GORMRefreshTokenRepository{db: db}
}

func wrapInternal(err error, repo, op string) *errs.Error {
	e := errs.Wrap(errs.EINTERNAL, err, "%s.%s failed", repo, op)
	e.Reportable = true
	return e
}

func (r *GORMRefreshTokenRepository) Add(ctx context.Context, token *authdomain.RefreshToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.RefreshTokenRepository.Add")
	defer end(&err)

	if dbErr := persistence.Conn(ctx, r.db).Create(refreshTokenToModel(token)).Error; dbErr != nil {
		return wrapInternal(dbErr, "refresh_token_repository", "Add")
	}
	return nil
}

func (r *GORMRefreshTokenRepository) Save(ctx context.Context, token *authdomain.RefreshToken) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.RefreshTokenRepository.Save")
	defer end(&err)

	model := refreshTokenToModel(token)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return wrapInternal(result.Error, "refresh_token_repository", "Save")
	}
	if result.RowsAffected == 0 {
		return authdomain.RefreshTokenStorageNotFound()
	}
	return nil
}

func (r *GORMRefreshTokenRepository) LockByTokenHash(ctx context.Context, tokenHash string) (token *authdomain.RefreshToken, err error) {
	ctx, end := persistence.Trace(ctx, "auth.RefreshTokenRepository.LockByTokenHash")
	defer end(&err)

	var model refreshTokenModel
	dbErr := persistence.Conn(ctx, r.db).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("token_hash = ?", tokenHash).
		First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, authdomain.RefreshTokenStorageNotFound()
	}
	if dbErr != nil {
		return nil, wrapInternal(dbErr, "refresh_token_repository", "LockByTokenHash")
	}
	return refreshTokenToDomain(&model), nil
}

func (r *GORMRefreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID, at time.Time) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.RefreshTokenRepository.RevokeFamily")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&refreshTokenModel{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		Update("revoked_at", at).Error
	if dbErr != nil {
		return wrapInternal(dbErr, "refresh_token_repository", "RevokeFamily")
	}
	return nil
}

func (r *GORMRefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID int64, at time.Time) (err error) {
	ctx, end := persistence.Trace(ctx, "auth.RefreshTokenRepository.RevokeAllForUser")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&refreshTokenModel{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		Update("revoked_at", at).Error
	if dbErr != nil {
		return wrapInternal(dbErr, "refresh_token_repository", "RevokeAllForUser")
	}
	return nil
}
