package authdomain_test

import (
	"testing"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain"
	"golang_boilerplate_module/internal/shared/domain/errs"
)

func issue(t *testing.T) *authdomain.RefreshToken {
	t.Helper()
	return authdomain.IssueRefreshToken(authdomain.RefreshTokenParams{
		UserID: 7, UserEmail: "a@b.c", JTI: "jti-1", RawToken: "raw-1", DeviceID: "phone",
	}, time.Now())
}

func TestRefreshToken_IssueHashesTokenAndStartsFamily(t *testing.T) {
	token := issue(t)
	s := token.Snapshot()
	if s.TokenHash != authdomain.HashToken("raw-1") || s.TokenHash == "raw-1" {
		t.Fatalf("token must be stored hashed, got %q", s.TokenHash)
	}
	if s.RotatedFrom != nil || s.Used || s.RevokedAt != nil {
		t.Fatalf("a fresh token starts unused and unlinked: %+v", s)
	}
}

func TestRefreshToken_DefaultsUnknownDevice(t *testing.T) {
	token := authdomain.IssueRefreshToken(authdomain.RefreshTokenParams{RawToken: "x"}, time.Now())
	if token.DeviceID() != authdomain.UnknownDevice {
		t.Fatalf("device = %q", token.DeviceID())
	}
}

func TestRefreshToken_ConsumeOnce(t *testing.T) {
	token := issue(t)
	if err := token.Consume(time.Now()); err != nil {
		t.Fatalf("first exchange must succeed: %v", err)
	}
	if !token.IsUsed() {
		t.Fatal("token must be marked used")
	}

	err := token.Consume(time.Now())
	if errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("second exchange must be rejected, got %v", err)
	}
	if !token.ReplayDetected() {
		t.Fatal("exchanging a used token is a replay")
	}
}

func TestRefreshToken_RevokedIsNotAReplay(t *testing.T) {
	now := time.Now()
	s := issue(t).Snapshot()
	s.Used, s.RevokedAt = true, &now
	token := authdomain.RestoreRefreshToken(s)

	if err := token.Consume(now); errs.ErrorCode(err) != errs.EUNAUTHORIZED {
		t.Fatalf("revoked token must be rejected, got %v", err)
	}
	if token.ReplayDetected() {
		t.Fatal("a family already revoked must not be reported as a new replay")
	}
}

func TestRefreshToken_SuccessorStaysInFamily(t *testing.T) {
	token := issue(t)
	next := token.Successor(authdomain.RefreshTokenParams{UserID: 7, JTI: "jti-2", RawToken: "raw-2"}, time.Now())

	if next.FamilyID() != token.FamilyID() {
		t.Fatal("successor must keep the family")
	}
	s := next.Snapshot()
	if s.RotatedFrom == nil || *s.RotatedFrom != token.ID() {
		t.Fatal("successor must link to its predecessor")
	}
	if next.DeviceID() != "phone" {
		t.Fatalf("successor keeps the device when none is given, got %q", next.DeviceID())
	}
	if next.ID() == token.ID() || s.Used {
		t.Fatal("successor is a new, unused token")
	}
}

func TestVerificationTokens_Consume(t *testing.T) {
	now := time.Now()

	email := authdomain.NewEmailVerificationToken(1, "a@b.c", "tok", now)
	if err := email.Consume(now.Add(time.Hour)); err != nil {
		t.Fatalf("valid token: %v", err)
	}
	if err := email.Consume(now.Add(time.Hour)); errs.ErrorCode(err) != errs.ECONFLICT {
		t.Fatalf("used token must conflict, got %v", err)
	}

	expired := authdomain.NewEmailVerificationToken(1, "a@b.c", "tok", now)
	if err := expired.Consume(now.Add(authdomain.EmailVerificationTTL + time.Second)); errs.ErrorCode(err) != errs.EEXPIRED {
		t.Fatalf("expired token, got %v", err)
	}

	reset := authdomain.NewPasswordResetToken(1, "a@b.c", "tok", now)
	if err := reset.Consume(now.Add(authdomain.PasswordResetTTL + time.Second)); errs.ErrorCode(err) != errs.EEXPIRED {
		t.Fatalf("expired reset token, got %v", err)
	}
	fresh := authdomain.NewPasswordResetToken(1, "a@b.c", "tok", now)
	if err := fresh.Consume(now); err != nil {
		t.Fatalf("valid reset token: %v", err)
	}
	if s := fresh.Snapshot(); !s.Used || s.UsedAt == nil {
		t.Fatal("reset token must record its use")
	}
}
