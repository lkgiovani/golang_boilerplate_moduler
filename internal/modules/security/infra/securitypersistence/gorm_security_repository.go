package securitypersistence

import (
	"context"
	"errors"
	"strings"
	"time"

	"golang_boilerplate_module/internal/modules/security/securitydomain"
	"golang_boilerplate_module/internal/modules/security/securitydomain/securityrepo"
	"golang_boilerplate_module/internal/shared/domain/errs"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
)

// GORMSecurityRepository implements securityrepo.SecurityRepository using GORM.
type GORMSecurityRepository struct {
	db *gorm.DB
}

func NewGORMSecurityRepository(db *gorm.DB) securityrepo.SecurityRepository {
	return &GORMSecurityRepository{db: db}
}

func wrapInternal(err error, op string) *errs.Error {
	e := errs.Wrap(errs.EINTERNAL, err, "security_repository.%s failed", op)
	e.Reportable = true
	return e
}

func (r *GORMSecurityRepository) CreateSuspiciousActivity(ctx context.Context, activity *securitydomain.SuspiciousActivity) (err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.CreateSuspiciousActivity")
	defer end(&err)

	model := activityToModel(activity)
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		return wrapInternal(dbErr, "CreateSuspiciousActivity")
	}
	activity.ID = model.ID
	return nil
}

func (r *GORMSecurityRepository) CountByUserAndSeverity(ctx context.Context, userID int64, severity securitydomain.Severity, since time.Time) (count int64, err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.CountByUserAndSeverity")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&suspiciousActivityModel{}).
		Where("user_id = ? AND severity = ? AND created_at >= ?", userID, string(severity), since).
		Count(&count).Error
	if dbErr != nil {
		return 0, wrapInternal(dbErr, "CountByUserAndSeverity")
	}
	return count, nil
}

func (r *GORMSecurityRepository) BlockUser(ctx context.Context, block *securitydomain.UserSecurityBlock) (err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.BlockUser")
	defer end(&err)

	model := blockToModel(block)
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		msg := dbErr.Error()
		if strings.Contains(msg, "23505") || strings.Contains(msg, "idx_unique_active_block") {
			return securityrepo.ErrAlreadyBlocked
		}
		return wrapInternal(dbErr, "BlockUser")
	}
	block.ID = model.ID
	return nil
}

func (r *GORMSecurityRepository) GetActiveBlock(ctx context.Context, userID int64) (block *securitydomain.UserSecurityBlock, err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.GetActiveBlock")
	defer func() {
		if errs.IsNotFound(err) {
			end(nil) // absence is an expected outcome, not a failed span
			return
		}
		end(&err)
	}()

	var model userSecurityBlockModel
	dbErr := persistence.Conn(ctx, r.db).
		Where("user_id = ? AND unblocked_at IS NULL", userID).
		First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, securitydomain.NoActiveBlock()
	}
	if dbErr != nil {
		return nil, wrapInternal(dbErr, "GetActiveBlock")
	}
	return blockToDomain(&model), nil
}

func (r *GORMSecurityRepository) AutoUnblock(ctx context.Context, userID int64) (err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.AutoUnblock")
	defer end(&err)

	dbErr := persistence.Conn(ctx, r.db).
		Model(&userSecurityBlockModel{}).
		Where("user_id = ? AND unblocked_at IS NULL", userID).
		Updates(map[string]any{"unblocked_at": time.Now(), "unblocked_by": nil}).Error
	if dbErr != nil {
		return wrapInternal(dbErr, "AutoUnblock")
	}
	return nil
}

func (r *GORMSecurityRepository) UnblockUser(ctx context.Context, userID int64, unblockedBy int64) (err error) {
	ctx, end := persistence.Trace(ctx, "security.SecurityRepository.UnblockUser")
	defer end(&err)

	result := persistence.Conn(ctx, r.db).
		Model(&userSecurityBlockModel{}).
		Where("user_id = ? AND unblocked_at IS NULL", userID).
		Updates(map[string]any{"unblocked_at": time.Now(), "unblocked_by": unblockedBy})
	if result.Error != nil {
		return wrapInternal(result.Error, "UnblockUser")
	}
	if result.RowsAffected == 0 {
		return securitydomain.NoActiveBlock()
	}
	return nil
}
