package usersdomain_test

import (
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

func str(s string) *string { return &s }

func TestNewUser(t *testing.T) {
	user, err := usersdomain.NewUser("Ana", "ana@example.com")
	if err != nil {
		t.Fatal(err)
	}
	s := user.Snapshot()
	if !s.Active || s.EmailVerified || s.Admin || s.Source != usersdomain.SourceLocal || s.PasswordHash != nil {
		t.Fatalf("unexpected initial state: %+v", s)
	}

	for _, c := range [][2]string{{"", "a@b.c"}, {"Ana", ""}} {
		if _, err := usersdomain.NewUser(c[0], c[1]); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("NewUser(%q, %q) must be rejected, got %v", c[0], c[1], err)
		}
	}
}

func TestUser_UpdateProfile(t *testing.T) {
	user, _ := usersdomain.NewUser("Ana", "ana@example.com")

	if err := user.UpdateProfile(nil, nil); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("nothing to update must be rejected, got %v", err)
	}
	if err := user.UpdateProfile(str(""), str("http://img")); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("empty name must be rejected, got %v", err)
	}
	if user.Snapshot().ImgURL != nil {
		t.Fatal("a rejected update must not change anything")
	}

	if err := user.UpdateProfile(str("Ana Maria"), str("http://img")); err != nil {
		t.Fatal(err)
	}
	if s := user.Snapshot(); s.Name != "Ana Maria" || s.ImgURL == nil || *s.ImgURL != "http://img" {
		t.Fatalf("unexpected profile: %+v", s)
	}
}

func TestUser_CredentialsAndAccess(t *testing.T) {
	user, _ := usersdomain.NewUser("Ana", "ana@example.com")
	if _, ok := user.PasswordHash(); ok {
		t.Fatal("a user created without credentials has no password")
	}
	user.SetPasswordHash("hash")
	if hash, ok := user.PasswordHash(); !ok || hash != "hash" {
		t.Fatal("password hash must be stored")
	}

	user.VerifyEmail()
	now := time.Now()
	user.RecordAccess(now)
	if s := user.Snapshot(); !s.EmailVerified || s.LastAccess == nil || !s.LastAccess.Equal(now) {
		t.Fatalf("unexpected state: %+v", s)
	}

	disabled := user.Snapshot()
	disabled.Active = false
	if err := usersdomain.RestoreUser(disabled).EnsureCanSignIn(); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("disabled account must not sign in, got %v", err)
	}
	if err := user.EnsureCanSignIn(); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePassword(t *testing.T) {
	if err := usersdomain.ValidatePassword("1234567"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("short password must be rejected, got %v", err)
	}
	if err := usersdomain.ValidatePassword("12345678"); err != nil {
		t.Fatal(err)
	}
}
