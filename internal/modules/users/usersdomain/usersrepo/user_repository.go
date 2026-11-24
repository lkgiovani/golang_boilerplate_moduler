package usersrepo

import (
	"context"

	"golang_boilerplate_module/internal/modules/users/usersdomain"
)

// UserRepository stores users. Lookups return ENOTFOUND
// (usersdomain.UserNotFound) when the user does not exist.
type UserRepository interface {
	// Add and Save return the user as persisted (id and timestamps filled).
	Add(ctx context.Context, user *usersdomain.User) (*usersdomain.User, error)
	Save(ctx context.Context, user *usersdomain.User) (*usersdomain.User, error)
	GetByID(ctx context.Context, id int64) (*usersdomain.User, error)
	GetByEmail(ctx context.Context, email string) (*usersdomain.User, error)
}
