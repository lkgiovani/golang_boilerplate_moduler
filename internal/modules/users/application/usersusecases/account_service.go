package usersusecases

import (
	"context"
	"sync"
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

	decoyOnce sync.Once
	decoyHash string
}

// decoyPassword is hashed once to build the hash that sign-in attempts for
// unknown accounts are compared against.
const decoyPassword = "decoy-password-never-matches"

func NewAccountService(users usersrepo.UserRepository, hasher usersprovider.PasswordHasher) userscontract.Accounts {
	return &AccountService{users: users, hasher: hasher}
}

func (s *AccountService) Register(ctx context.Context, in userscontract.RegisterInput) (userscontract.Account, error) {
	if in.Name == "" || in.Email == "" || in.Password == "" {
		return userscontract.Account{}, usersdomain.MissingRegistrationFields()
	}
	if err := usersdomain.ValidatePassword(in.Password); err != nil {
		return userscontract.Account{}, err
	}
	email, err := usersdomain.NormalizeEmail(in.Email)
	if err != nil {
		return userscontract.Account{}, err
	}
	if err := ensureEmailAvailable(ctx, s.users, email); err != nil {
		return userscontract.Account{}, err
	}

	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return userscontract.Account{}, usersdomain.FailedToHashPassword(err)
	}
	user, err := usersdomain.NewLocalUser(in.Name, email, hash)
	if err != nil {
		return userscontract.Account{}, err
	}

	created, err := s.users.Add(ctx, user)
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(created), nil
}

// Authenticate verifies credentials.
//
// Every failure costs one password comparison and answers "invalid
// credentials": the response and its timing must not tell whether the email
// has an account. Only a caller that proved the password learns that the
// account is disabled.
func (s *AccountService) Authenticate(ctx context.Context, email, password string) (userscontract.Account, error) {
	normalized, err := usersdomain.NormalizeEmail(email)
	if err != nil {
		s.burnComparison(password)
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}

	user, err := s.users.GetByEmail(ctx, normalized)
	if errs.IsNotFound(err) {
		s.burnComparison(password)
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}
	if err != nil {
		return userscontract.Account{}, err
	}

	hash, hasPassword := user.PasswordHash()
	if !hasPassword {
		s.burnComparison(password)
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}
	// A password longer than the hashing limit cannot be the one that was
	// stored: accepting it would compare only its first bytes.
	if !s.hasher.Matches(hash, password) || len(password) > usersdomain.MaxPasswordBytes {
		return userscontract.Account{}, usersdomain.InvalidCredentials()
	}
	if err := user.EnsureCanSignIn(); err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(user), nil
}

// burnComparison spends the time of a real password check on a hash that
// never matches.
func (s *AccountService) burnComparison(password string) {
	s.decoyOnce.Do(func() {
		// On failure the decoy stays empty and the comparison is skipped:
		// sign-in keeps working, only the timing protection is lost.
		s.decoyHash, _ = s.hasher.Hash(decoyPassword)
	})
	if s.decoyHash != "" {
		_ = s.hasher.Matches(s.decoyHash, password)
	}
}

func (s *AccountService) Get(ctx context.Context, id int64) (userscontract.Account, error) {
	user, err := s.users.GetByID(ctx, id)
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(user), nil
}

func (s *AccountService) GetByEmail(ctx context.Context, email string) (userscontract.Account, error) {
	normalized, err := usersdomain.NormalizeEmail(email)
	if err != nil {
		// An address that is not valid has no account.
		return userscontract.Account{}, usersdomain.UserNotFound()
	}
	user, err := s.users.GetByEmail(ctx, normalized)
	if err != nil {
		return userscontract.Account{}, err
	}
	return toAccount(user), nil
}

func (s *AccountService) ConfirmEmail(ctx context.Context, id int64) error {
	return s.change(ctx, id, func(user *usersdomain.User) error {
		user.VerifyEmail()
		return nil
	})
}

func (s *AccountService) ChangePassword(ctx context.Context, id int64, current, next string) error {
	if len(next) < usersdomain.MinPasswordLength {
		return usersdomain.NewPasswordTooShort()
	}
	if len(next) > usersdomain.MaxPasswordBytes {
		return usersdomain.NewPasswordTooLong()
	}
	if err := usersdomain.ValidatePassword(next); err != nil {
		return err
	}
	return s.change(ctx, id, func(user *usersdomain.User) error {
		hash, hasPassword := user.PasswordHash()
		if !hasPassword {
			return usersdomain.NoLocalPassword()
		}
		if !s.hasher.Matches(hash, current) {
			return usersdomain.CurrentPasswordIncorrect()
		}
		return s.setPassword(user, next)
	})
}

func (s *AccountService) ResetPassword(ctx context.Context, id int64, next string) error {
	if err := usersdomain.ValidatePassword(next); err != nil {
		return err
	}
	return s.change(ctx, id, func(user *usersdomain.User) error {
		return s.setPassword(user, next)
	})
}

func (s *AccountService) RecordAccess(ctx context.Context, id int64, at time.Time) error {
	return s.change(ctx, id, func(user *usersdomain.User) error {
		user.RecordAccess(at)
		return nil
	})
}

// change loads a user, applies a behavior and saves the result.
func (s *AccountService) change(ctx context.Context, id int64, apply func(*usersdomain.User) error) error {
	user, err := s.users.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := apply(user); err != nil {
		return err
	}
	_, err = s.users.Save(ctx, user)
	return err
}

func (s *AccountService) setPassword(user *usersdomain.User, plain string) error {
	hash, err := s.hasher.Hash(plain)
	if err != nil {
		return usersdomain.FailedToHashPassword(err)
	}
	user.SetPasswordHash(hash)
	return nil
}

// ensureEmailAvailable is the single place that enforces "one account per
// email" before insertion (the unique index is the last line of defense).
// email must be in its canonical form.
func ensureEmailAvailable(ctx context.Context, users usersrepo.UserRepository, email string) error {
	_, err := users.GetByEmail(ctx, email)
	if err == nil {
		return usersdomain.EmailTaken()
	}
	if errs.IsNotFound(err) {
		return nil
	}
	return err
}

func toAccount(u *usersdomain.User) userscontract.Account {
	s := u.Snapshot()
	return userscontract.Account{
		ID: s.ID, Name: s.Name, Email: s.Email, ImgURL: s.ImgURL, Admin: s.Admin, Active: s.Active,
		EmailVerified: s.EmailVerified, Source: s.Source, Metadata: s.Metadata, LastAccess: s.LastAccess,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}
