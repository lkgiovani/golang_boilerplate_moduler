package usersusecases

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/modules/users/usersdomain/usersprovider"
	"golang_boilerplate_module/internal/modules/users/usersdomain/usersrepo"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

// AccountService is the application service behind userscontract.Accounts:
// the only way other modules reach user data and credentials.
type AccountService struct {
	users  usersrepo.UserRepository
	hasher usersprovider.PasswordHasher
}

func NewAccountService(users usersrepo.UserRepository, hasher usersprovider.PasswordHasher) userscontract.Accounts {
	return &AccountService{users: users, hasher: hasher}
}

func (s *AccountService) Register(ctx context.Context, in userscontract.RegisterInput) (userscontract.Account, error) {
	if in.Name == "" || in.Email == "" || in.Password == "" {
		return userscontract.Account{}, usersdomain.MissingRegistrationFields()
	}
	if len(in.Password) < usersdomain.MinPasswordLength {
		return userscontract.Account{}, usersdomain.PasswordTooShort()
	}
	if err := s.ensureEmailAvailable(ctx, in.Email); err != nil {
		return userscontract.Account{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return userscontract.Account{}, usersdomain.FailedToHashPassword(err)
	}

	created, err := s.users.Add(ctx, &usersdomain.User{
		Name:     in.Name,
		Email:    in.Email,
		Password: &hash,
		Active:   true,
		Source:   "LOCAL",
	})
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(created), nil
}

func (s *AccountService) Authenticate(ctx context.Context, email, password string) (userscontract.Account, error) {
	user, err := s.users.GetByEmail(ctx, email)
	if errs.IsNotFound(err) {
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}
	if err != nil {
		return userscontract.Account{}, err
	}
	if !user.Active {
		return userscontract.Account{}, usersdomain.AccountDisabled()
	}
	if user.Password == nil || !s.hasher.Matches(*user.Password, password) {
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}
	return toAccount(user), nil
}

func (s *AccountService) Get(ctx context.Context, id int64) (userscontract.Account, error) {
	user, err := s.users.GetByID(ctx, id)
	if errs.IsNotFound(err) {
		return userscontract.Account{}, usersdomain.UserNotFound()
	}
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(user), nil
}

func (s *AccountService) GetByEmail(ctx context.Context, email string) (userscontract.Account, error) {
	user, err := s.users.GetByEmail(ctx, email)
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(user), nil
}

func (s *AccountService) ConfirmEmail(ctx context.Context, id int64) error {
	_, err := s.users.UpdateByID(ctx, id, map[string]any{"email_verified": true})
	return err
}

func (s *AccountService) ChangePassword(ctx context.Context, id int64, current, next string) error {
	if len(next) < usersdomain.MinPasswordLength {
		return usersdomain.NewPasswordTooShort()
	}
	user, err := s.users.GetByID(ctx, id)
	if errs.IsNotFound(err) {
		return usersdomain.UserNotFound()
	}
	if err != nil {
		return err
	}
	if user.Password == nil {
		return usersdomain.NoLocalPassword()
	}
	if !s.hasher.Matches(*user.Password, current) {
		return usersdomain.CurrentPasswordIncorrect()
	}
	return s.setPassword(ctx, id, next)
}

func (s *AccountService) ResetPassword(ctx context.Context, id int64, next string) error {
	if len(next) < usersdomain.MinPasswordLength {
		return usersdomain.PasswordTooShort()
	}
	return s.setPassword(ctx, id, next)
}

func (s *AccountService) RecordAccess(ctx context.Context, id int64, at time.Time) error {
	_, err := s.users.UpdateByID(ctx, id, map[string]any{"last_access": at})
	return err
}

func (s *AccountService) setPassword(ctx context.Context, id int64, plain string) error {
	hash, err := s.hasher.Hash(plain)
	if err != nil {
		return usersdomain.FailedToHashPassword(err)
	}
	_, err = s.users.UpdateByID(ctx, id, map[string]any{"password": hash})
	return err
}

func (s *AccountService) ensureEmailAvailable(ctx context.Context, email string) error {
	_, err := s.users.GetByEmail(ctx, email)
	if err == nil {
		return usersdomain.EmailTaken(email)
	}
	if errs.IsNotFound(err) {
		return nil
	}
	return err
}

func toAccount(u *usersdomain.User) userscontract.Account {
	account := userscontract.Account{
		ID:            u.ID,
		Name:          u.Name,
		Email:         u.Email,
		ImgURL:        u.ImgURL,
		Admin:         u.Admin,
		Active:        u.Active,
		EmailVerified: u.EmailVerified,
		Source:        u.Source,
		Metadata:      u.Metadata,
		LastAccess:    u.LastAccess,
		CreatedAt:     u.CreatedAt,
	}
	if u.UpdatedAt.Valid {
		updated := u.UpdatedAt.Time
		account.UpdatedAt = &updated
	}
	return account
}
