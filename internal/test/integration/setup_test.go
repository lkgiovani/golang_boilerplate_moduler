package integration

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"

	"golang_boilerplate_module/internal/bootstrap"
	paymentmock "golang_boilerplate_module/internal/modules/payments/infra/mock"
	"golang_boilerplate_module/internal/modules/plans/plansdomain/plansprovider"
	"golang_boilerplate_module/internal/shared/domain/providers"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
)

var (
	fiberApp       *fiber.App
	dbURL          string
	cacheProvider  providers.CacheProvider
	emailProvider  providers.EmailProvider
	mailhogAPIAddr string
	mockGateway    *paymentmock.Gateway
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	pgContainer, err := postgres.Run(ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("boilerplate"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(30*time.Second),
		),
	)
	if err != nil {
		panic("start postgres: " + err.Error())
	}
	defer func() { _ = pgContainer.Terminate(ctx) }()

	dbURL, err = pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic("postgres connection string: " + err.Error())
	}

	redisContainer, err := tcredis.Run(ctx, "redis:7.4-alpine")
	if err != nil {
		panic("start redis: " + err.Error())
	}
	defer func() { _ = redisContainer.Terminate(ctx) }()

	redisURL, err := redisContainer.ConnectionString(ctx)
	if err != nil {
		panic("redis connection string: " + err.Error())
	}

	mailhogContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "mailhog/mailhog:v1.0.1",
			ExposedPorts: []string{"1025/tcp", "8025/tcp"},
			WaitingFor:   wait.ForListeningPort("8025/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		panic("start mailhog: " + err.Error())
	}
	defer func() { _ = mailhogContainer.Terminate(ctx) }()

	mailhogSMTPHost, err := mailhogContainer.Host(ctx)
	if err != nil {
		panic("mailhog host: " + err.Error())
	}
	mailhogSMTPPort, err := mailhogContainer.MappedPort(ctx, "1025/tcp")
	if err != nil {
		panic("mailhog smtp port: " + err.Error())
	}
	mailhogHTTPPort, err := mailhogContainer.MappedPort(ctx, "8025/tcp")
	if err != nil {
		panic("mailhog http port: " + err.Error())
	}
	mailhogAPIAddr = fmt.Sprintf("%s:%s", mailhogSMTPHost, mailhogHTTPPort.Port())

	if err := applyMigrations(dbURL); err != nil {
		panic("migrations: " + err.Error())
	}

	os.Setenv("DATABASE_URL", dbURL)
	os.Setenv("REDIS_URL", redisURL)
	os.Setenv("SERVICE_NAME", "boilerplate-api-test")
	os.Setenv("PORT", "3000")
	os.Setenv("APP_ENV", "test")
	os.Setenv("LOG_LEVEL", "error")
	os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	os.Setenv("SMTP_HOST", mailhogSMTPHost)
	os.Setenv("SMTP_PORT", mailhogSMTPPort.Port())
	os.Setenv("SMTP_USER", "")
	os.Setenv("SMTP_PASSWORD", "")
	os.Setenv("EMAIL_FROM", "noreply@example.com")
	os.Setenv("EMAIL_FROM_NAME", "SaaS Boilerplate")
	// Random-looking values: the config refuses short or sample secrets.
	os.Setenv("JWT_ACCESS_SECRET", "Xq7vN2mK9pL4rT8wZ1cB6hJ3yF5dG0sA-access")
	os.Setenv("JWT_REFRESH_SECRET", "Rf3kW8nQ1zM6tY9uE2vC5xP7bH0jL4gS-refresh")
	os.Setenv("JWT_ACCESS_EXPIRY_MIN", "15")
	os.Setenv("JWT_REFRESH_EXPIRY_DAYS", "7")
	os.Setenv("JWT_ISSUER", "saas-boilerplate-test")
	os.Setenv("STRIPE_SECRET_KEY", "sk_test_fake_for_integration_tests")
	os.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_fake_for_integration_tests")
	os.Setenv("PAYMENT_GATEWAY", "stripe")
	// The containers listen in plaintext on localhost.
	os.Setenv("DATABASE_SSLMODE", "disable")
	os.Setenv("REDIS_REQUIRE_TLS", "false")
	os.Setenv("SMTP_REQUIRE_TLS", "false")
	// Most tests log in right after registering; the verification flow is
	// covered by tests that turn the requirement on through the use case.
	os.Setenv("REQUIRE_EMAIL_VERIFICATION", "false")
	// The suite sends many requests from one address.
	os.Setenv("RATE_LIMIT_GLOBAL_MAX", "100000")
	os.Setenv("RATE_LIMIT_AUTH_MAX", "100000")
	os.Setenv("RATE_LIMIT_ACCOUNT_MAX", "100000")
	os.Setenv("APP_BASE_URL", "http://localhost:3000")
	os.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	os.Setenv("ALLOWED_RETURN_ORIGINS", "https://example.com,https://app.example.com,http://localhost,http://x")

	app := fxtest.New(
		&testing.T{},
		bootstrap.App,
		// The same mock stands in for both gateway ports, under the configured name.
		fx.Decorate(func() (plansprovider.PaymentGateway, plansprovider.WebhookParser) {
			mockGateway = newMockGateway()
			return mockGateway, mockGateway
		}),
		fx.Invoke(func(a *fiber.App, _ providers.LoggerProvider, cp providers.CacheProvider, ep providers.EmailProvider) {
			fiberApp = a
			cacheProvider = cp
			emailProvider = ep
		}),
	)
	app.RequireStart()
	defer app.RequireStop()

	os.Exit(m.Run())
}

// applyMigrations executes the real Flyway files from /migrations in version
// order, so the tests exercise exactly the schema production runs.
func applyMigrations(url string) error {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer db.Close()

	files, err := filepath.Glob(filepath.Join("..", "..", "..", "migrations", "V*__*.sql"))
	if err != nil {
		return fmt.Errorf("glob migrations: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("no migration files found")
	}

	version := func(path string) int {
		name := filepath.Base(path)
		n, _ := strconv.Atoi(name[1:strings.Index(name, "__")])
		return n
	}
	sort.Slice(files, func(i, j int) bool { return version(files[i]) < version(files[j]) })

	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("read %s: %w", file, err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			return fmt.Errorf("apply %s: %w", filepath.Base(file), err)
		}
	}
	return nil
}

func truncateUsers(t *testing.T) {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("truncate open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("TRUNCATE TABLE users RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func request(req *http.Request) (*http.Response, error) {
	// http.NewRequest with a bare path leaves Host empty; fasthttp rejects
	// a request without one.
	if req.Host == "" {
		req.Host = "localhost"
	}
	return fiberApp.Test(req, 10_000)
}

func truncatePlans(t *testing.T) {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("truncate open: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("TRUNCATE TABLE payment_events, subscriptions, plans RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate plans: %v", err)
	}
}

// createAdminToken registers a user, sets admin=true in DB, logs in, and returns the access token.
func createAdminToken(t *testing.T) string {
	t.Helper()

	reg := registerUser(t, "Admin User", "admin@example.com", "s3cure-Pass-123")

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec("UPDATE users SET admin = true WHERE id = $1", reg.User.ID); err != nil {
		t.Fatalf("set admin: %v", err)
	}

	login := loginUser(t, "admin@example.com", "s3cure-Pass-123")
	return login.TokenPair.AccessToken
}

// createUserToken registers a regular user, logs in, and returns the access token and user ID.
func createUserToken(t *testing.T, email string) (string, int64) {
	t.Helper()

	reg := registerUser(t, "Regular User", email, "s3cure-Pass-123")
	login := loginUser(t, email, "s3cure-Pass-123")
	return login.TokenPair.AccessToken, reg.User.ID
}

// newMockGateway builds the gateway mock as the app sees it: named after the
// configured gateway and signed with its header.
func newMockGateway() *paymentmock.Gateway {
	return &paymentmock.Gateway{SignatureHeaderValue: "Stripe-Signature", NameValue: "stripe"}
}

// resetMockGateway zeroes all Called/LastInput/Return fields on the global mock
// so each test starts from a clean state. Call from inside a test or t.Cleanup.
func resetMockGateway(t *testing.T) {
	t.Helper()
	if mockGateway == nil {
		t.Fatal("mockGateway not initialized — fx wiring missing?")
	}
	*mockGateway = *newMockGateway()
}

// seedPlan inserts a plan row directly via SQL and returns its ID.
func seedPlan(t *testing.T, slug, gatewayPriceID string) int64 {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	var id int64
	err = db.QueryRow(`
		INSERT INTO plans (name, slug, price_cents, currency, billing_interval, features, gateway_price_id, gateway_name)
		VALUES ($1, $1, 2990, 'BRL', 'monthly', '{}', $2, 'stripe') RETURNING id
	`, slug, gatewayPriceID).Scan(&id)
	if err != nil {
		t.Fatalf("seed plan: %v", err)
	}
	return id
}

// seedActiveSubscription inserts an active subscription row for the given user/plan.
// gatewaySubscriptionID may be empty for "no remote sub yet" scenarios.
func seedActiveSubscription(t *testing.T, userID, planID int64, gatewayCustomerID, gatewaySubscriptionID string) int64 {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var subSQLValue any
	if gatewaySubscriptionID == "" {
		subSQLValue = nil
	} else {
		subSQLValue = gatewaySubscriptionID
	}

	var id int64
	err = db.QueryRow(`
		INSERT INTO subscriptions (user_id, plan_id, status, gateway_subscription_id, gateway_customer_id, gateway_name)
		VALUES ($1, $2, 'active', $3, $4, 'stripe') RETURNING id
	`, userID, planID, subSQLValue, gatewayCustomerID).Scan(&id)
	if err != nil {
		t.Fatalf("seed subscription: %v", err)
	}
	return id
}

// promoteToAdmin sets users.admin = true for a given user ID.
func promoteToAdmin(t *testing.T, userID int64) {
	t.Helper()
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec("UPDATE users SET admin = true WHERE id = $1", userID); err != nil {
		t.Fatalf("promote admin: %v", err)
	}
}

var (
	sharedAdminMu     sync.Mutex
	sharedAdminAccess string
)

// sharedAdminToken returns an admin access token for tests that only need
// "some administrator". Admin rights are read from the database on every
// request, so the account must still exist: it is created again after the
// users table was truncated.
func sharedAdminToken(t *testing.T) string {
	t.Helper()
	sharedAdminMu.Lock()
	defer sharedAdminMu.Unlock()

	const email = "shared-admin@example.com"
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	var exists bool
	if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM users WHERE email = $1 AND admin)", email).Scan(&exists); err != nil {
		t.Fatalf("look up shared admin: %v", err)
	}
	if !exists || sharedAdminAccess == "" {
		if _, err := db.Exec("DELETE FROM users WHERE email = $1", email); err != nil {
			t.Fatalf("reset shared admin: %v", err)
		}
		reg := registerUser(t, "Shared Admin", email, "s3cure-Pass-123")
		promoteToAdmin(t, reg.User.ID)
		sharedAdminAccess = loginUser(t, email, "s3cure-Pass-123").TokenPair.AccessToken
	}
	return sharedAdminAccess
}
