package userspersistence

import (
	"context"
	"errors"
	"time"

	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/modules/users/usersdomain/usersrepo"
	"golang_boilerplate_module/internal/shared/infra/persistence"

	"gorm.io/gorm"
)

// GORMUserRepository implements usersrepo.UserRepository using GORM.
type GORMUserRepository struct {
	db *gorm.DB
}

func NewGORMUserRepository(db *gorm.DB) usersrepo.UserRepository {
	return &GORMUserRepository{db: db}
}

func (r *GORMUserRepository) Add(ctx context.Context, user *usersdomain.User) (created *usersdomain.User, err error) {
	ctx, end := persistence.Trace(ctx, "users.UserRepository.Add")
	defer end(&err)

	model := toModel(user)
	if dbErr := persistence.Conn(ctx, r.db).Create(model).Error; dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "User")
	}
	return toDomain(model), nil
}

// Save writes the fields that changed since the user was loaded (see
// usersdomain.User.Changed) and returns the row as it is now.
//
// It never writes the whole row: a full write would put back every column
// this request read earlier, undoing whatever another request changed in
// between (a password reset, a deactivation, an email confirmation).
func (r *GORMUserRepository) Save(ctx context.Context, user *usersdomain.User) (saved *usersdomain.User, err error) {
	ctx, end := persistence.Trace(ctx, "users.UserRepository.Save")
	defer end(&err)

	model := toModel(user)
	if updates := changedColumns(user, model); len(updates) > 0 {
		updates["updated_at"] = time.Now()
		result := persistence.Conn(ctx, r.db).Model(&userModel{}).Where("id = ?", model.ID).Updates(updates)
		if result.Error != nil {
			return nil, persistence.FromGORM(result.Error, "User")
		}
		if result.RowsAffected == 0 {
			return nil, usersdomain.UserNotFound()
		}
	}

	var current userModel
	dbErr := persistence.Conn(ctx, r.db).Where("id = ?", model.ID).First(&current).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, usersdomain.UserNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "User")
	}
	return toDomain(&current), nil
}

// changedColumns maps the changed fields of the aggregate to their columns.
func changedColumns(user *usersdomain.User, model *userModel) map[string]any {
	updates := make(map[string]any)
	for _, field := range user.Changed() {
		switch field {
		case usersdomain.FieldName:
			updates["name"] = model.Name
		case usersdomain.FieldImgURL:
			updates["img_url"] = model.ImgURL
		case usersdomain.FieldPasswordHash:
			updates["password"] = model.Password
		case usersdomain.FieldEmailVerified:
			updates["email_verified"] = model.EmailVerified
		case usersdomain.FieldLastAccess:
			updates["last_access"] = model.LastAccess
		}
	}
	return updates
}

func (r *GORMUserRepository) GetByID(ctx context.Context, id int64) (*usersdomain.User, error) {
	return r.first(ctx, "users.UserRepository.GetByID", "id = ?", id)
}

func (r *GORMUserRepository) GetByEmail(ctx context.Context, email string) (*usersdomain.User, error) {
	return r.first(ctx, "users.UserRepository.GetByEmail", "email = ?", email)
}

func (r *GORMUserRepository) first(ctx context.Context, op, query string, args ...any) (user *usersdomain.User, err error) {
	ctx, end := persistence.Trace(ctx, op)
	defer end(&err)

	var model userModel
	dbErr := persistence.Conn(ctx, r.db).Where(query, args...).First(&model).Error
	if errors.Is(dbErr, gorm.ErrRecordNotFound) {
		return nil, usersdomain.UserNotFound()
	}
	if dbErr != nil {
		return nil, persistence.FromGORM(dbErr, "User")
	}
	return toDomain(&model), nil
}
