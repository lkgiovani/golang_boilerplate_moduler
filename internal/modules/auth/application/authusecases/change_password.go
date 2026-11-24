package authusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/shared/application/usecase"
)

// ChangePasswordInput holds the current and new passwords of an
// authenticated user.
type ChangePasswordInput struct {
	UserID          int64
	CurrentPassword string
	NewPassword     string
}

// ChangePasswordUseCase replaces the password of the authenticated user.
type ChangePasswordUseCase struct {
	accounts userscontract.Accounts
}

func NewChangePasswordUseCase(accounts userscontract.Accounts) usecase.UseCase[ChangePasswordInput, usecase.None] {
	return &ChangePasswordUseCase{accounts: accounts}
}

func (uc *ChangePasswordUseCase) Execute(ctx context.Context, input ChangePasswordInput) (usecase.None, error) {
	if input.CurrentPassword == "" || input.NewPassword == "" {
		return usecase.None{}, authdomain.MissingPasswordFields()
	}
	return usecase.None{}, uc.accounts.ChangePassword(ctx, input.UserID, input.CurrentPassword, input.NewPassword)
}
