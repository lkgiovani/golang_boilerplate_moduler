package usersusecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/users/application/usersusecases"
	"golang_boilerplate_module/internal/modules/users/userscontract"
	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

// fakeUsers is an in-memory UserRepository.
type fakeUsers struct {
	rows   []*usersdomain.User
	failOn error
}

func (f *fakeUsers) Add(_ context.Context, u *usersdomain.User) (*usersdomain.User, error) {
	if f.failOn != nil {
		return nil, f.failOn
	}
	s := u.Snapshot()
	s.ID = int64(len(f.rows) + 1)
	s.CreatedAt = time.Now()
	stored := usersdomain.RestoreUser(s)
	f.rows = append(f.rows, stored)
	return stored, nil
}

func (f *fakeUsers) Save(_ context.Context, u *usersdomain.User) (*usersdomain.User, error) {
	for i, row := range f.rows {
		if row.ID() == u.ID() {
			f.rows[i] = u
			return u, nil
		}
	}
	return nil, usersdomain.UserNotFound()
}

func (f *fakeUsers) GetByID(_ context.Context, id int64) (*usersdomain.User, error) {
	if f.failOn != nil {
		return nil, f.failOn
	}
	for _, row := range f.rows {
		if row.ID() == id {
			return usersdomain.RestoreUser(row.Snapshot()), nil
		}
	}
	return nil, usersdomain.UserNotFound()
}

func (f *fakeUsers) GetByEmail(_ context.Context, email string) (*usersdomain.User, error) {
	if f.failOn != nil {
		return nil, f.failOn
	}
	for _, row := range f.rows {
		if row.Email() == email {
			return usersdomain.RestoreUser(row.Snapshot()), nil
		}
	}
	return nil, usersdomain.UserNotFound()
}

// plainHasher makes hashes readable in assertions and counts comparisons.
type plainHasher struct {
	comparisons *int
}

func (plainHasher) Hash(plain string) (string, error) { return "hashed:" + plain, nil }
func (h plainHasher) Matches(hash, plain string) bool {
	if h.comparisons != nil {
		*h.comparisons++
	}
	return hash == "hashed:"+plain
}

func newAccounts() (userscontract.Accounts, *fakeUsers) {
	repo := &fakeUsers{}
	return usersusecases.NewAccountService(repo, plainHasher{}), repo
}

func register(t *testing.T, accounts userscontract.Accounts) userscontract.Account {
	t.Helper()
	account, err := accounts.Register(context.Background(), userscontract.RegisterInput{Name: "Ana", Email: "ana@example.com", Password: "s3cure-Pass-123"})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return account
}

func TestAccounts_Register(t *testing.T) {
	accounts, repo := newAccounts()
	account := register(t, accounts)

	if account.ID == 0 || !account.Active || account.EmailVerified || account.Source != usersdomain.SourceLocal {
		t.Fatalf("unexpected account: %+v", account)
	}
	if hash, _ := repo.rows[0].PasswordHash(); hash != "hashed:s3cure-Pass-123" {
		t.Fatalf("password must be stored hashed, got %q", hash)
	}

	ctx := context.Background()
	cases := map[string]struct {
		in   userscontract.RegisterInput
		code errs.Code
	}{
		"missing fields":     {userscontract.RegisterInput{Email: "x@y.z", Password: "s3cure-Pass-123"}, errs.EBADREQUEST},
		"short password":     {userscontract.RegisterInput{Name: "Bia", Email: "bia@example.com", Password: "short"}, errs.EBADREQUEST},
		"password over 72":   {userscontract.RegisterInput{Name: "Bia", Email: "bia@example.com", Password: strings.Repeat("p", 73)}, errs.EBADREQUEST},
		"invalid email":      {userscontract.RegisterInput{Name: "Bia", Email: "bia@example.com\r\nBcc: x@example.com", Password: "s3cure-Pass-123"}, errs.EBADREQUEST},
		"email taken":        {userscontract.RegisterInput{Name: "Ana 2", Email: "ana@example.com", Password: "s3cure-Pass-123"}, errs.EDUPLICATION},
		"email taken, cased": {userscontract.RegisterInput{Name: "Ana 3", Email: " ANA@Example.com ", Password: "s3cure-Pass-123"}, errs.EDUPLICATION},
	}
	for name, tc := range cases {
		if _, err := accounts.Register(ctx, tc.in); errs.ErrorCode(err) != tc.code {
			t.Errorf("%s: expected %s, got %v", name, tc.code, err)
		}
	}
	if len(repo.rows) != 1 {
		t.Fatalf("rejected registrations must not create users, got %d", len(repo.rows))
	}
}

func TestAccounts_Authenticate(t *testing.T) {
	accounts, repo := newAccounts()
	register(t, accounts)
	ctx := context.Background()

	if account, err := accounts.Authenticate(ctx, "ana@example.com", "s3cure-Pass-123"); err != nil || account.Email != "ana@example.com" {
		t.Fatalf("valid credentials: %v", err)
	}
	if _, err := accounts.Authenticate(ctx, "  Ana@EXAMPLE.com", "s3cure-Pass-123"); err != nil {
		t.Fatalf("the email is matched in its canonical form: %v", err)
	}
	for name, creds := range map[string][2]string{
		"wrong password":   {"ana@example.com", "nope"},
		"unknown email":    {"ghost@example.com", "s3cure-Pass-123"},
		"malformed email":  {"not-an-email", "s3cure-Pass-123"},
		"password over 72": {"ana@example.com", "s3cure-Pass-123" + strings.Repeat("x", 70)},
	} {
		_, err := accounts.Authenticate(ctx, creds[0], creds[1])
		if errs.ErrorCode(err) != errs.EUNAUTHORIZED || errs.ErrorMessage(err) != "invalid credentials" {
			t.Errorf("%s: expected the uniform invalid credentials error, got %v", name, err)
		}
	}

	// An infrastructure failure is not "invalid credentials".
	repo.failOn = errs.Errorf(errs.EINTERNAL, "db down")
	if _, err := accounts.Authenticate(ctx, "ana@example.com", "s3cure-Pass-123"); errs.ErrorCode(err) != errs.EINTERNAL {
		t.Fatalf("infrastructure errors must not be masked, got %v", err)
	}
}

// An unknown email must cost the same password comparison as a known one,
// so the response time does not reveal which emails have an account.
func TestAccounts_AuthenticateUnknownEmailComparesAPassword(t *testing.T) {
	comparisons := 0
	repo := &fakeUsers{}
	accounts := usersusecases.NewAccountService(repo, plainHasher{comparisons: &comparisons})
	ctx := context.Background()

	if _, err := accounts.Authenticate(ctx, "ghost@example.com", "s3cure-Pass-123"); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("unknown email: %v", err)
	}
	if comparisons != 1 {
		t.Fatalf("unknown email made %d password comparisons, want 1", comparisons)
	}
}

// The disabled state is only revealed to whoever knows the password.
func TestAccounts_AuthenticateDisabledAccount(t *testing.T) {
	accounts, repo := newAccounts()
	register(t, accounts)
	disabled := repo.rows[0].Snapshot()
	disabled.Active = false
	repo.rows[0] = usersdomain.RestoreUser(disabled)
	ctx := context.Background()

	if _, err := accounts.Authenticate(ctx, "ana@example.com", "wrong-password"); errs.ErrorMessage(err) != "invalid credentials" {
		t.Fatalf("wrong password on a disabled account must look like any failure, got %v", err)
	}
	if _, err := accounts.Authenticate(ctx, "ana@example.com", "s3cure-Pass-123"); errs.ErrorMessage(err) != "account disabled" {
		t.Fatalf("right password on a disabled account, got %v", err)
	}
}

func TestAccounts_PasswordChanges(t *testing.T) {
	accounts, repo := newAccounts()
	account := register(t, accounts)
	ctx := context.Background()

	if err := accounts.ChangePassword(ctx, account.ID, "wrong", "newpassword1"); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("wrong current password, got %v", err)
	}
	if err := accounts.ChangePassword(ctx, account.ID, "s3cure-Pass-123", "short"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("short new password, got %v", err)
	}
	if err := accounts.ChangePassword(ctx, account.ID, "s3cure-Pass-123", strings.Repeat("n", 73)); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("new password over 72 bytes, got %v", err)
	}
	if err := accounts.ChangePassword(ctx, account.ID, "s3cure-Pass-123", "newpassword1"); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Authenticate(ctx, "ana@example.com", "newpassword1"); err != nil {
		t.Fatalf("new password must work: %v", err)
	}

	if err := accounts.ResetPassword(ctx, account.ID, "short"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("reset obeys the password policy, got %v", err)
	}
	if err := accounts.ResetPassword(ctx, account.ID, "resetpassword"); err != nil {
		t.Fatal(err)
	}
	if hash, _ := repo.rows[0].PasswordHash(); hash != "hashed:resetpassword" {
		t.Fatalf("unexpected hash %q", hash)
	}
	if err := accounts.ResetPassword(ctx, 999, "resetpassword"); !errs.IsNotFound(err) {
		t.Fatalf("unknown user, got %v", err)
	}
}

func TestAccounts_ConfirmEmailAndRecordAccess(t *testing.T) {
	accounts, _ := newAccounts()
	account := register(t, accounts)
	ctx := context.Background()
	now := time.Now()

	if err := accounts.ConfirmEmail(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	if err := accounts.RecordAccess(ctx, account.ID, now); err != nil {
		t.Fatal(err)
	}
	got, err := accounts.Get(ctx, account.ID)
	if err != nil || !got.EmailVerified || got.LastAccess == nil || !got.LastAccess.Equal(now) {
		t.Fatalf("unexpected account: %+v (%v)", got, err)
	}
	if _, err := accounts.GetByEmail(ctx, "ghost@example.com"); !errs.IsNotFound(err) {
		t.Fatalf("unknown email, got %v", err)
	}
	if _, err := accounts.GetByEmail(ctx, "not an email"); !errs.IsNotFound(err) {
		t.Fatalf("malformed email, got %v", err)
	}
	if got, err := accounts.GetByEmail(ctx, "ANA@example.com"); err != nil || got.ID != account.ID {
		t.Fatalf("lookup must use the canonical form: %+v (%v)", got, err)
	}
}

func TestCreateUser(t *testing.T) {
	repo := &fakeUsers{}
	uc := usersusecases.NewCreateUserUseCase(repo)
	ctx := context.Background()

	out, err := uc.Execute(ctx, usersusecases.CreateUserInput{Name: "João Silva", Email: "joao@example.com"})
	if err != nil || out.ID != 1 || out.Name != "João Silva" || out.Email != "joao@example.com" {
		t.Fatalf("unexpected result %+v (%v)", out, err)
	}
	if _, err := uc.Execute(ctx, usersusecases.CreateUserInput{Name: "Outro", Email: "joao@example.com"}); errs.ErrorCode(err) != errs.EDUPLICATION {
		t.Fatalf("duplicate email, got %v", err)
	}
	if _, err := uc.Execute(ctx, usersusecases.CreateUserInput{Name: "Outro", Email: "JOAO@example.com"}); errs.ErrorCode(err) != errs.EDUPLICATION {
		t.Fatalf("duplicate email in another case, got %v", err)
	}
	if _, err := uc.Execute(ctx, usersusecases.CreateUserInput{Email: "x@y.z"}); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("missing name, got %v", err)
	}

	boom := errors.New("insert failed")
	failing := usersusecases.NewCreateUserUseCase(&fakeUsers{failOn: boom})
	if _, err := failing.Execute(ctx, usersusecases.CreateUserInput{Name: "A", Email: "a@b.co"}); !errors.Is(err, boom) {
		t.Fatalf("repository errors must propagate, got %v", err)
	}
}

func TestGetUserAndProfile(t *testing.T) {
	repo := &fakeUsers{}
	ctx := context.Background()
	created, _ := usersusecases.NewCreateUserUseCase(repo).Execute(ctx, usersusecases.CreateUserInput{Name: "Ana", Email: "ana@example.com"})

	if out, err := usersusecases.NewGetUserUseCase(repo).Execute(ctx, usersusecases.GetUserInput{ID: created.ID}); err != nil || out.Email != "ana@example.com" {
		t.Fatalf("get user: %+v (%v)", out, err)
	}
	if _, err := usersusecases.NewGetUserUseCase(repo).Execute(ctx, usersusecases.GetUserInput{ID: 99}); !errs.IsNotFound(err) {
		t.Fatalf("unknown user, got %v", err)
	}

	name := "Ana Maria"
	profile, err := usersusecases.NewUpdateMeUseCase(repo).Execute(ctx, usersusecases.UpdateMeInput{UserID: created.ID, Name: &name})
	if err != nil || profile.Name != "Ana Maria" {
		t.Fatalf("update me: %+v (%v)", profile, err)
	}
	if _, err := usersusecases.NewUpdateMeUseCase(repo).Execute(ctx, usersusecases.UpdateMeInput{UserID: created.ID}); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("nothing to update, got %v", err)
	}
	me, err := usersusecases.NewGetMeUseCase(repo).Execute(ctx, usersusecases.GetMeInput{UserID: created.ID})
	if err != nil || me.Name != "Ana Maria" {
		t.Fatalf("get me: %+v (%v)", me, err)
	}
}
