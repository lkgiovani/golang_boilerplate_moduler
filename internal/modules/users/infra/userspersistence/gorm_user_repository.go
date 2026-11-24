package userspersistence

import (
	"context"
	"errors"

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

func (r *GORMUserRepository) Save(ctx context.Context, user *usersdomain.User) (saved *usersdomain.User, err error) {
	ctx, end := persistence.Trace(ctx, "users.UserRepository.Save")
	defer end(&err)

	model := toModel(user)
	result := persistence.Conn(ctx, r.db).Model(model).Select("*").Omit("created_at").Where("id = ?", model.ID).Updates(model)
	if result.Error != nil {
		return nil, persistence.FromGORM(result.Error, "User")
	}
	if result.RowsAffected == 0 {
		return nil, usersdomain.UserNotFound()
	}
	return toDomain(model), nil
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
