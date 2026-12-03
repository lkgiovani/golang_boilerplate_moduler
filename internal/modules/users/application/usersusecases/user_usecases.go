package usersusecases

import (
	"context"

	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/modules/users/usersdomain/usersrepo"
	"golang_boilerplate_module/internal/shared/application/usecase"
)

// UserOutput is the public summary of a user.
type UserOutput struct {
	ID    int64
	Name  string
	Email string
}

func toUserOutput(u *usersdomain.User) UserOutput {
	return UserOutput{ID: u.ID(), Name: u.Name(), Email: u.Email()}
}

// ProfileOutput is the full profile of the authenticated user.
type ProfileOutput = userscontract.Account

// CreateUserInput holds the data to create a user without credentials.
type CreateUserInput struct {
	Name  string
	Email string
}

// CreateUserUseCase creates a user.
type CreateUserUseCase struct {
	users usersrepo.UserRepository
}

func NewCreateUserUseCase(users usersrepo.UserRepository) usecase.UseCase[CreateUserInput, UserOutput] {
	return &CreateUserUseCase{users: users}
}

func (uc *CreateUserUseCase) Execute(ctx context.Context, input CreateUserInput) (UserOutput, error) {
	user, err := usersdomain.NewUser(input.Name, input.Email)
	if err != nil {
		return UserOutput{}, err
	}
	if err := ensureEmailAvailable(ctx, uc.users, user.Email()); err != nil {
		return UserOutput{}, err
	}
	created, err := uc.users.Add(ctx, user)
	if err != nil {
		return UserOutput{}, err
	}
	return toUserOutput(created), nil
}

// GetUserInput identifies a user.
type GetUserInput struct {
	ID int64
}

// GetUserUseCase returns the public summary of a user.
type GetUserUseCase struct {
	users usersrepo.UserRepository
}

func NewGetUserUseCase(users usersrepo.UserRepository) usecase.UseCase[GetUserInput, UserOutput] {
	return &GetUserUseCase{users: users}
}

func (uc *GetUserUseCase) Execute(ctx context.Context, input GetUserInput) (UserOutput, error) {
	user, err := uc.users.GetByID(ctx, input.ID)
	if err != nil {
		return UserOutput{}, err
	}
	return toUserOutput(user), nil
}

// GetMeInput identifies the authenticated user.
type GetMeInput struct {
	UserID int64
}

// GetMeUseCase returns the profile of the authenticated user.
type GetMeUseCase struct {
	users usersrepo.UserRepository
}

func NewGetMeUseCase(users usersrepo.UserRepository) usecase.UseCase[GetMeInput, ProfileOutput] {
	return &GetMeUseCase{users: users}
}

func (uc *GetMeUseCase) Execute(ctx context.Context, input GetMeInput) (ProfileOutput, error) {
	user, err := uc.users.GetByID(ctx, input.UserID)
	if err != nil {
		return ProfileOutput{}, err
	}
	return toAccount(user), nil
}

// UpdateMeInput holds the profile fields to change (nil = keep).
type UpdateMeInput struct {
	UserID int64
	Name   *string
	ImgURL *string
}

// UpdateMeUseCase changes the profile of the authenticated user.
type UpdateMeUseCase struct {
	users usersrepo.UserRepository
}

func NewUpdateMeUseCase(users usersrepo.UserRepository) usecase.UseCase[UpdateMeInput, ProfileOutput] {
	return &UpdateMeUseCase{users: users}
}

func (uc *UpdateMeUseCase) Execute(ctx context.Context, input UpdateMeInput) (ProfileOutput, error) {
	user, err := uc.users.GetByID(ctx, input.UserID)
	if err != nil {
		return ProfileOutput{}, err
	}
	if err := user.UpdateProfile(input.Name, input.ImgURL); err != nil {
		return ProfileOutput{}, err
	}
	saved, err := uc.users.Save(ctx, user)
	if err != nil {
		return ProfileOutput{}, err
	}
	return toAccount(saved), nil
}
