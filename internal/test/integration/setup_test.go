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

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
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
			Image:        "mailhog/mailhog:latest",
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
	os.Setenv("JWT_ACCESS_SECRET", "test-access-secret-32-characters!")
	os.Setenv("JWT_REFRESH_SECRET", "test-refresh-secret-32-characters")
	os.Setenv("JWT_ACCESS_EXPIRY_MIN", "15")
	os.Setenv("JWT_REFRESH_EXPIRY_DAYS", "7")
	os.Setenv("JWT_ISSUER", "saas-boilerplate-test")
	os.Setenv("STRIPE_SECRET_KEY", "sk_test_fake_for_integration_tests")
	os.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_fake_for_integration_tests")
	os.Setenv("PAYMENT_GATEWAY", "stripe")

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

	reg := registerUser(t, "Admin User", "admin@example.com", "password123")

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec("UPDATE users SET admin = true WHERE id = $1", reg.User.ID); err != nil {
		t.Fatalf("set admin: %v", err)
	}

	login := loginUser(t, "admin@example.com", "password123")
	return login.TokenPair.AccessToken
}

// createUserToken registers a regular user, logs in, and returns the access token and user ID.
func createUserToken(t *testing.T, email string) (string, int64) {
	t.Helper()

	reg := registerUser(t, "Regular User", email, "password123")
	login := loginUser(t, email, "password123")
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
	sharedAdminOnce   sync.Once
	sharedAdminAccess string
)

// sharedAdminToken returns an admin access token for tests that only need
// "some administrator". The token stays valid after the users table is
// truncated, so it is created once.
func sharedAdminToken(t *testing.T) string {
	t.Helper()
	sharedAdminOnce.Do(func() {
		reg := registerUser(t, "Shared Admin", "shared-admin@example.com", "password123")
		promoteToAdmin(t, reg.User.ID)
		sharedAdminAccess = loginUser(t, "shared-admin@example.com", "password123").TokenPair.AccessToken
	})
	return sharedAdminAccess
}
