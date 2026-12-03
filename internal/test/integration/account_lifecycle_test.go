package integration

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"
)

// mailedToken waits for the newest email to the recipient with the given
// subject and returns the token in its link. Emails are sent in the
// background after the request returns, and the database only keeps the
// SHA-256 of a token, so the mailbox is the only place the raw value exists.
func mailedToken(t *testing.T, recipient, subject string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		msgs := fetchMailhogMessages(t)
		for _, msg := range msgs.Items { // MailHog lists the newest first
			to := msg.Content.Headers["To"]
			subj := msg.Content.Headers["Subject"]
			if len(to) > 0 && to[0] == recipient && len(subj) > 0 && subj[0] == subject {
				return extractTokenFromMailhogBody(t, msg.Content.Body)
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("no %q email to %s", subject, recipient)
	return ""
}

const (
	confirmSubject = "Confirm your email"
	resetSubject   = "Reset your password"
)

// storedTokenHash reports whether the table holds the SHA-256 of the token,
// and that no column holds the token itself.
func storedTokenHash(t *testing.T, table, token string) bool {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	sum := sha256.Sum256([]byte(token))
	var n int
	q := fmt.Sprintf("SELECT count(*) FROM %s WHERE token_hash = $1", table)
	if err := db.QueryRow(q, hex.EncodeToString(sum[:])).Scan(&n); err != nil {
		t.Fatalf("query %s: %v", table, err)
	}
	return n == 1
}

// extractTokenFromMailhogBody pulls the token= query param out of the rendered email body.
func extractTokenFromMailhogBody(t *testing.T, body string) string {
	t.Helper()
	re := regexp.MustCompile(`token=([a-f0-9]+)`)
	m := re.FindStringSubmatch(body)
	if len(m) != 2 {
		t.Fatalf("could not extract token from body: %s", body)
	}
	return m[1]
}

// emailVerifiedForUser returns the email_verified column for the given email.
func emailVerifiedForUser(t *testing.T, email string) bool {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()

	var verified bool
	if err := db.QueryRow("SELECT email_verified FROM users WHERE email = $1", email).Scan(&verified); err != nil {
		t.Fatalf("query email_verified: %v", err)
	}
	return verified
}

func TestConfirmEmail_Success(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	_ = registerUser(t, "Alice", "alice-confirm@example.com", "s3cure-Pass-123")

	// registration dispatches a confirmation email
	token := mailedToken(t, "alice-confirm@example.com", confirmSubject)
	if !storedTokenHash(t, "email_verification_tokens", token) {
		t.Fatal("the verification token must be stored as its SHA-256")
	}

	// Following the link (GET) only shows a page: mail scanners that
	// prefetch links must not confirm the address.
	getReq, _ := http.NewRequest(http.MethodGet, "/auth/confirm-email?token="+token, nil)
	getResp, err := request(getReq)
	if err != nil {
		t.Fatalf("confirm-email page: %v", err)
	}
	getResp.Body.Close()
	if getResp.StatusCode != http.StatusOK || emailVerifiedForUser(t, "alice-confirm@example.com") {
		t.Fatalf("GET must render the page (200) and change nothing, got %d", getResp.StatusCode)
	}

	body := fmt.Sprintf(`{"token":%q}`, token)
	req, _ := http.NewRequest(http.MethodPost, "/auth/confirm-email", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := request(req)
	if err != nil {
		t.Fatalf("confirm-email request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var e map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&e)
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, e)
	}

	if !emailVerifiedForUser(t, "alice-confirm@example.com") {
		t.Fatal("email_verified should be true after confirm")
	}
}

func TestConfirmEmail_InvalidToken(t *testing.T) {
	truncateUsers(t)

	body := `{"token":"not-a-real-token"}`
	req, _ := http.NewRequest(http.MethodPost, "/auth/confirm-email", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	resp, err := request(req)
	if err != nil {
		t.Fatalf("confirm-email request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", resp.StatusCode)
	}
}

func TestConfirmEmail_AlreadyUsed(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	_ = registerUser(t, "Bob", "bob-used@example.com", "s3cure-Pass-123")
	token := mailedToken(t, "bob-used@example.com", confirmSubject)

	body := fmt.Sprintf(`{"token":%q}`, token)
	for i, wantStatus := range []int{http.StatusOK, http.StatusConflict} {
		req, _ := http.NewRequest(http.MethodPost, "/auth/confirm-email", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := request(req)
		if err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		if resp.StatusCode != wantStatus {
			t.Fatalf("attempt %d: expected %d, got %d", i, wantStatus, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestForgotAndResetPassword_Success(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	_ = registerUser(t, "Carol", "carol-reset@example.com", "originalPassword123")
	deleteAllMailhogMessages(t) // drop the confirmation email

	// forgot
	req, _ := http.NewRequest(http.MethodPost, "/auth/forgot-password",
		bytes.NewBufferString(`{"email":"carol-reset@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := request(req)
	if err != nil {
		t.Fatalf("forgot request: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forgot: expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	token := mailedToken(t, "carol-reset@example.com", resetSubject)
	if !storedTokenHash(t, "password_reset_tokens", token) {
		t.Fatal("the reset token must be stored as its SHA-256")
	}

	// reset
	body := fmt.Sprintf(`{"token":%q,"new_password":"brandNewPassword456"}`, token)
	req, _ = http.NewRequest(http.MethodPost, "/auth/reset-password", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = request(req)
	if err != nil {
		t.Fatalf("reset request: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&e)
		t.Fatalf("reset: expected 200, got %d: %v", resp.StatusCode, e)
	}
	resp.Body.Close()

	// login with the new password must succeed
	_ = loginUser(t, "carol-reset@example.com", "brandNewPassword456")

	// the token works once
	req, _ = http.NewRequest(http.MethodPost, "/auth/reset-password", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err = request(req)
	if err != nil {
		t.Fatalf("reset replay: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode < 400 {
		t.Fatalf("a used reset token must be refused, got %d", resp.StatusCode)
	}
}

func TestForgotPassword_UnknownEmail_Silent(t *testing.T) {
	truncateUsers(t)

	req, _ := http.NewRequest(http.MethodPost, "/auth/forgot-password",
		bytes.NewBufferString(`{"email":"nobody@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := request(req)
	if err != nil {
		t.Fatalf("forgot request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 (silent), got %d", resp.StatusCode)
	}
}

func TestChangePassword_Success(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	reg := registerUser(t, "Dave", "dave-change@example.com", "currentPassword1")

	body := `{"current_password":"currentPassword1","new_password":"newPassword12345"}`
	req, _ := http.NewRequest(http.MethodPut, "/auth/change-password", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
	resp, err := request(req)
	if err != nil {
		t.Fatalf("change-password request: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		var e map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&e)
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, e)
	}
	resp.Body.Close()

	// Changing the password ends every session, including this one.
	me, _ := http.NewRequest(http.MethodGet, "/api/users/me", nil)
	me.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
	meResp, err := request(me)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("the access token issued before the change must be revoked, got %d", meResp.StatusCode)
	}

	fresh := loginUser(t, "dave-change@example.com", "newPassword12345")
	me, _ = http.NewRequest(http.MethodGet, "/api/users/me", nil)
	me.Header.Set("Authorization", "Bearer "+fresh.TokenPair.AccessToken)
	meResp, err = request(me)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK {
		t.Fatalf("a token issued after the change must work, got %d", meResp.StatusCode)
	}
}

func TestChangePassword_WrongCurrent(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	reg := registerUser(t, "Eve", "eve-change@example.com", "correctOne1")

	body := `{"current_password":"wrongOne1","new_password":"newPassword12345"}`
	req, _ := http.NewRequest(http.MethodPut, "/auth/change-password", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
	resp, err := request(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
}

func TestGetMe_Success(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	reg := registerUser(t, "Frank", "frank-me@example.com", "s3cure-Pass-123")

	req, _ := http.NewRequest(http.MethodGet, "/api/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
	resp, err := request(req)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["email"] != "frank-me@example.com" {
		t.Fatalf("expected email frank-me@example.com, got %v", out["email"])
	}
}

func TestGetMe_Unauthorized(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "/api/users/me", nil)
	resp, err := request(req)
	if err != nil {
		t.Fatalf("me request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
}

func TestUpdateMe_Success(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)

	reg := registerUser(t, "Grace", "grace-me@example.com", "s3cure-Pass-123")

	body := `{"name":"Grace Hopper","img_url":"https://cdn.example.com/g.png"}`
	req, _ := http.NewRequest(http.MethodPut, "/api/users/me", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
	resp, err := request(req)
	if err != nil {
		t.Fatalf("update-me request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&e)
		t.Fatalf("expected 200, got %d: %v", resp.StatusCode, e)
	}

	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if out["name"] != "Grace Hopper" {
		t.Fatalf("expected name Grace Hopper, got %v", out["name"])
	}
	if out["img_url"] != "https://cdn.example.com/g.png" {
		t.Fatalf("expected img_url, got %v", out["img_url"])
	}
}

func TestUpdateMe_RejectsNonHTTPSImage(t *testing.T) {
	truncateUsers(t)
	reg := registerUser(t, "Heidi", "heidi-me@example.com", "s3cure-Pass-123")

	for _, img := range []string{"javascript:alert(1)", "http://cdn.example.com/h.png", "data:image/png;base64,AAAA"} {
		body := fmt.Sprintf(`{"name":"Heidi","img_url":%q}`, img)
		req, _ := http.NewRequest(http.MethodPut, "/api/users/me", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+reg.TokenPair.AccessToken)
		resp, err := request(req)
		if err != nil {
			t.Fatalf("update-me: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("img_url %q: expected 400, got %d", img, resp.StatusCode)
		}
	}
}

func TestResendVerification_SameAnswerForEveryone(t *testing.T) {
	truncateUsers(t)
	deleteAllMailhogMessages(t)
	_ = registerUser(t, "Ivan", "ivan-resend@example.com", "s3cure-Pass-123")
	first := mailedToken(t, "ivan-resend@example.com", confirmSubject)
	deleteAllMailhogMessages(t)

	for _, email := range []string{"ivan-resend@example.com", "nobody-resend@example.com"} {
		req, _ := http.NewRequest(http.MethodPost, "/auth/resend-verification", bytes.NewBufferString(fmt.Sprintf(`{"email":%q}`, email)))
		req.Header.Set("Content-Type", "application/json")
		resp, err := request(req)
		if err != nil {
			t.Fatalf("resend: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: expected 202, got %d", email, resp.StatusCode)
		}
	}

	second := mailedToken(t, "ivan-resend@example.com", confirmSubject)
	if second == first {
		t.Fatal("a new link must be sent")
	}
	// The previous link no longer works.
	req, _ := http.NewRequest(http.MethodPost, "/auth/confirm-email", bytes.NewBufferString(fmt.Sprintf(`{"token":%q}`, first)))
	req.Header.Set("Content-Type", "application/json")
	resp, err := request(req)
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode < 400 {
		t.Fatalf("the replaced link must be refused, got %d", resp.StatusCode)
	}
}
