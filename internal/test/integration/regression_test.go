package integration

import (
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"

	"golang_boilerplate_module/internal/modules/plans/plansdomain"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
)

// send performs a JSON request and returns status and body.
func send(t *testing.T, method, path, body, bearer string, headers map[string]string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := request(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

var stripeSignature = map[string]string{"Stripe-Signature": "whsec_valid_test"}

// A refresh token is exchanged exactly once, even under concurrency; the
// replays condemn the family, so not even the winner's new token survives.
func TestRegression_RefreshTokenIsExchangedOnce(t *testing.T) {
	t.Cleanup(func() { truncateUsers(t) })
	reg := registerUser(t, "Race", "race@example.com", "s3cure-Pass-123")
	body := fmt.Sprintf(`{"refresh_token":%q}`, reg.TokenPair.RefreshToken)

	const n = 20
	codes := make([]int, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			codes[i], _ = send(t, http.MethodPost, "/auth/refresh", body, "", nil)
		}(i)
	}
	close(start)
	wg.Wait()

	succeeded := 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			succeeded++
		case http.StatusUnauthorized, http.StatusForbidden:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	if succeeded != 1 {
		t.Fatalf("exactly one exchange must succeed, got %d", succeeded)
	}

	var live int
	if err := openDB(t).QueryRow(`SELECT count(*) FROM refresh_tokens WHERE user_id = $1 AND revoked_at IS NULL`, reg.User.ID).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != 0 {
		t.Fatalf("a replay must revoke the whole family, %d tokens still live", live)
	}
}

// Unique violations reach the client as 409, not 500.
func TestRegression_DuplicatePlanSlugIsConflict(t *testing.T) {
	t.Cleanup(func() { truncatePlans(t); truncateUsers(t) })
	token := createAdminToken(t)
	body := `{"name":"Pro","slug":"pro","price_cents":2990,"billing_interval":"monthly"}`

	if status, raw := send(t, http.MethodPost, "/api/plans", body, token, nil); status != http.StatusCreated {
		t.Fatalf("first create: %d %s", status, raw)
	}
	if status, raw := send(t, http.MethodPost, "/api/plans", body, token, nil); status != http.StatusConflict {
		t.Fatalf("duplicate slug: expected 409, got %d %s", status, raw)
	}
}

// Updating a plan is held to the same rules as creating it.
func TestRegression_UpdatePlanValidates(t *testing.T) {
	t.Cleanup(func() { truncatePlans(t); truncateUsers(t) })
	token := createAdminToken(t)
	id := seedPlan(t, "basic", "price_basic")
	path := fmt.Sprintf("/api/plans/%d", id)

	for name, body := range map[string]string{"empty name": `{"name":""}`, "invalid interval": `{"billing_interval":"weekly"}`} {
		if status, raw := send(t, http.MethodPut, path, body, token, nil); status != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d %s", name, status, raw)
		}
	}
	if status, raw := send(t, http.MethodPut, path, `{"name":"Basic Plus"}`, token, nil); status != http.StatusOK {
		t.Fatalf("valid update: %d %s", status, raw)
	}
}

// A webhook that fails is applied by the gateway retry instead of being
// swallowed as "already processed".
func TestRegression_FailedWebhookIsRetried(t *testing.T) {
	t.Cleanup(func() { truncatePlans(t); truncateUsers(t) })
	resetMockGateway(t)
	db := openDB(t)

	var userID int64
	if err := db.QueryRow(`INSERT INTO users (name, email, password, email_verified) VALUES ('U', 'retry@test.com', 'x', true) RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	planID := seedPlan(t, "pro", "price_pro")
	subID := seedActiveSubscription(t, userID, planID, "cus_retry", "sub_retry")

	// A status that leaked past the adapter is rejected by the domain: the handler fails.
	mockGateway.ParseEventReturn = &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventSubscriptionUpdated, GatewayEventID: "evt_retry",
		GatewaySubscriptionRef: "sub_retry", Status: "unpaid",
	}
	if status, _ := send(t, http.MethodPost, "/api/webhooks/stripe", `{}`, "", stripeSignature); status < 400 {
		t.Fatalf("a failing handler must not acknowledge the event, got %d", status)
	}
	var processed bool
	var failure sql.NullString
	if err := db.QueryRow(`SELECT processed, error FROM payment_events WHERE gateway_event_id = 'evt_retry'`).Scan(&processed, &failure); err != nil {
		t.Fatal(err)
	}
	if processed || !failure.Valid {
		t.Fatalf("failed event must be logged unprocessed with its reason (processed=%v, error=%q)", processed, failure.String)
	}

	// The gateway retries the same event id, now well-formed.
	mockGateway.ParseEventReturn = &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventSubscriptionUpdated, GatewayEventID: "evt_retry",
		GatewaySubscriptionRef: "sub_retry", Status: plansdomain.StatusPastDue,
	}
	if status, raw := send(t, http.MethodPost, "/api/webhooks/stripe", `{}`, "", stripeSignature); status != http.StatusOK {
		t.Fatalf("retry: %d %s", status, raw)
	}
	var status string
	if err := db.QueryRow(`SELECT status FROM subscriptions WHERE id = $1`, subID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "past_due" {
		t.Fatalf("the retry must apply the event, status is %q", status)
	}
}

// With two checkouts open, the completed session activates its own plan.
func TestRegression_CheckoutActivatesThePaidPlan(t *testing.T) {
	t.Cleanup(func() { truncatePlans(t); truncateUsers(t) })
	resetMockGateway(t)
	db := openDB(t)

	seedPlan(t, "plan-a", "price_a")
	planB := seedPlan(t, "plan-b", "price_b")
	token, userID := createUserToken(t, "two-checkouts@example.com")

	checkout := func(slug, session string) (int, string) {
		mockGateway.NextCheckoutSessionID = session
		body := fmt.Sprintf(`{"plan_slug":%q,"success_url":"http://x/s","cancel_url":"http://x/c"}`, slug)
		return send(t, http.MethodPost, "/api/subscriptions/checkout", body, token, nil)
	}
	if status, raw := checkout("plan-a", "cs_a"); status != http.StatusOK {
		t.Fatalf("checkout plan-a: %d %s", status, raw)
	}
	// One checkout at a time: a second one while the first is open is refused.
	if status, raw := checkout("plan-b", "cs_b"); status != http.StatusConflict {
		t.Fatalf("second checkout while one is pending: expected 409, got %d %s", status, raw)
	}
	// Once the first session is past its lifetime, a new checkout replaces it.
	if _, err := db.Exec(`UPDATE subscriptions SET created_at = NOW() - INTERVAL '25 hours' WHERE user_id = $1`, userID); err != nil {
		t.Fatalf("age checkout: %v", err)
	}
	if status, raw := checkout("plan-b", "cs_b"); status != http.StatusOK {
		t.Fatalf("checkout plan-b: %d %s", status, raw)
	}

	var customer string
	if err := db.QueryRow(`SELECT gateway_customer_id FROM billing_customers WHERE user_id = $1`, userID).Scan(&customer); err != nil {
		t.Fatalf("billing customer: %v", err)
	}

	// The user pays the second session.
	mockGateway.ParseEventReturn = &plansprovider.PaymentEvent{
		Type: plansprovider.PaymentEventCheckoutCompleted, GatewayEventID: "evt_paid_b",
		GatewayCustomerRef: customer, GatewaySubscriptionRef: "sub_b", GatewayCheckoutSessionRef: "cs_b",
	}
	if status, raw := send(t, http.MethodPost, "/api/webhooks/stripe", `{}`, "", stripeSignature); status != http.StatusOK {
		t.Fatalf("webhook: %d %s", status, raw)
	}

	var activePlan int64
	if err := db.QueryRow(`SELECT plan_id FROM subscriptions WHERE user_id = $1 AND status = 'active'`, userID).Scan(&activePlan); err != nil {
		t.Fatalf("active subscription: %v", err)
	}
	if activePlan != planB {
		t.Fatalf("the paid plan (%d) must be the active one, got %d", planB, activePlan)
	}
}

// Looking up or creating users directly is administrative.
func TestRegression_UsersAdminEndpointsRequireAdmin(t *testing.T) {
	t.Cleanup(func() { truncateUsers(t) })
	token, userID := createUserToken(t, "regular@example.com")
	lookup := fmt.Sprintf("/api/users/%d", userID)
	create := `{"name":"Ghost","email":"ghost@example.com"}`

	if status, _ := send(t, http.MethodGet, lookup, "", "", nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous lookup: expected 401, got %d", status)
	}
	if status, _ := send(t, http.MethodPost, "/api/users", create, "", nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous create: expected 401, got %d", status)
	}
	if status, _ := send(t, http.MethodGet, lookup, "", token, nil); status != http.StatusForbidden {
		t.Errorf("regular user lookup: expected 403, got %d", status)
	}
	if status, _ := send(t, http.MethodPost, "/api/users", create, token, nil); status != http.StatusForbidden {
		t.Errorf("regular user create: expected 403, got %d", status)
	}
	if status, raw := send(t, http.MethodGet, "/api/users/me", "", token, nil); status != http.StatusOK {
		t.Errorf("own profile must stay available: %d %s", status, raw)
	}
}

// Three replays of a stolen refresh token within the policy window block the account.
func TestRegression_RepeatedTokenReplayBlocksAccount(t *testing.T) {
	t.Cleanup(func() { truncateUsers(t) })
	const email, password = "replay@example.com", "s3cure-Pass-123"
	registerUser(t, "Replay", email, password)

	for i := 0; i < 3; i++ {
		login := loginUser(t, email, password)
		body := fmt.Sprintf(`{"refresh_token":%q}`, login.TokenPair.RefreshToken)
		if status, raw := send(t, http.MethodPost, "/auth/refresh", body, "", nil); status != http.StatusOK {
			t.Fatalf("round %d first exchange: %d %s", i, status, raw)
		}
		if status, _ := send(t, http.MethodPost, "/auth/refresh", body, "", nil); status != http.StatusUnauthorized {
			t.Fatalf("round %d replay: expected 401, got %d", i, status)
		}
	}

	loginBody := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
	if status, raw := send(t, http.MethodPost, "/auth/login", loginBody, "", nil); status != http.StatusForbidden {
		t.Fatalf("blocked account must not sign in: expected 403, got %d %s", status, raw)
	}
}
