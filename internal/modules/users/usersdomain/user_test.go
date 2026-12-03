package usersdomain_test

import (
	"strings"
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
	if err := user.UpdateProfile(str(""), str("https://img.example.com/a.png")); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("empty name must be rejected, got %v", err)
	}
	if user.Snapshot().ImgURL != nil {
		t.Fatal("a rejected update must not change anything")
	}

	for _, bad := range []string{"http://img.example.com/a.png", "javascript:alert(1)", "data:image/png;base64,AAAA", "/relative.png", "https://user:pw@img.example.com/a.png"} {
		if err := user.UpdateProfile(str("Ana Maria"), str(bad)); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("img_url %q must be rejected, got %v", bad, err)
		}
	}
	if s := user.Snapshot(); s.Name != "Ana" || s.ImgURL != nil {
		t.Fatalf("a rejected update must not change anything: %+v", s)
	}

	if err := user.UpdateProfile(str("Ana Maria"), str("https://img.example.com/a.png")); err != nil {
		t.Fatal(err)
	}
	if s := user.Snapshot(); s.Name != "Ana Maria" || s.ImgURL == nil || *s.ImgURL != "https://img.example.com/a.png" {
		t.Fatalf("unexpected profile: %+v", s)
	}

	if err := user.UpdateProfile(nil, str("")); err != nil {
		t.Fatal(err)
	}
	if user.Snapshot().ImgURL != nil {
		t.Fatal("an empty img_url removes the picture")
	}
}

func TestUser_ChangedTracksOnlyModifiedFields(t *testing.T) {
	stored, _ := usersdomain.NewUser("Ana", "ana@example.com")
	user := usersdomain.RestoreUser(stored.Snapshot())
	if len(user.Changed()) != 0 {
		t.Fatalf("a restored user has no changes, got %v", user.Changed())
	}

	user.RecordAccess(time.Now())
	if got := user.Changed(); len(got) != 1 || got[0] != usersdomain.FieldLastAccess {
		t.Fatalf("Changed() = %v, want [last_access] only", got)
	}

	user.SetPasswordHash("h")
	user.VerifyEmail()
	if got := user.Changed(); len(got) != 3 {
		t.Fatalf("Changed() = %v, want three fields", got)
	}
}

func TestNormalizeEmail(t *testing.T) {
	valid := map[string]string{
		"ana@example.com":          "ana@example.com",
		"  Ana.Maria@Example.COM ": "ana.maria@example.com",
		"first+tag@sub.example.io": "first+tag@sub.example.io",
	}
	for in, want := range valid {
		got, err := usersdomain.NormalizeEmail(in)
		if err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	invalid := []string{
		"", "plain", "@example.com", "ana@", "ana@localhost", "ana@@example.com",
		"ana@example.com\r\nBcc: x@example.com", "ana@example.com\nBcc: x@example.com",
		"ana@example.com,bob@example.com", "ana @example.com", "Ana <ana@example.com>",
		"ana..b@example.com", ".ana@example.com", "ana@-example.com", "ana@exa_mple.com",
		"\"quoted\"@example.com",
	}
	for _, in := range invalid {
		if _, err := usersdomain.NormalizeEmail(in); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("NormalizeEmail(%q) must be rejected, got %v", in, err)
		}
	}
}

func TestUserName_Limits(t *testing.T) {
	if _, err := usersdomain.NewUser(strings.Repeat("a", usersdomain.MaxNameLength+1), "a@example.com"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Errorf("overlong name must be rejected, got %v", err)
	}
	if _, err := usersdomain.NewUser("Ana\nVisit evil.example", "a@example.com"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Errorf("name with a line break must be rejected, got %v", err)
	}
	user, err := usersdomain.NewUser("Ana Maria", "a@example.com")
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("é", usersdomain.MaxNameLength)
	if err := user.UpdateProfile(&long, nil); err != nil {
		t.Errorf("a name of exactly the limit (multi-byte) is valid, got %v", err)
	}
	blank := "   "
	if err := user.UpdateProfile(&blank, nil); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Errorf("blank name must be rejected, got %v", err)
	}
}

func TestNewUser_NormalizesEmail(t *testing.T) {
	user, err := usersdomain.NewUser("Ana", " Ana@Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if user.Email() != "ana@example.com" {
		t.Fatalf("email = %q, want the canonical form", user.Email())
	}
	if _, err := usersdomain.NewUser("Ana", "ana@example.com\r\nBcc: x@example.com"); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("an address with a line break must be rejected, got %v", err)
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
	if err := usersdomain.ValidatePassword("correct horse"); err != nil {
		t.Fatal(err)
	}
	for _, common := range []string{"password123", "Password123", "12345678", "qwertyuiop"} {
		if err := usersdomain.ValidatePassword(common); errs.ErrorCode(err) != errs.EBADREQUEST {
			t.Errorf("common password %q must be rejected, got %v", common, err)
		}
	}
	if err := usersdomain.ValidatePassword(strings.Repeat("ab", usersdomain.MaxPasswordBytes/2)); err != nil {
		t.Fatalf("a password of exactly the limit is valid, got %v", err)
	}
	if err := usersdomain.ValidatePassword(strings.Repeat("a", usersdomain.MaxPasswordBytes+1)); errs.ErrorCode(err) != errs.EBADREQUEST {
		t.Fatalf("a password longer than bcrypt reads must be rejected, got %v", err)
	}
}
