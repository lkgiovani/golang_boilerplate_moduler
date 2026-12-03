package config

import (
	"strings"
	"testing"
)

const (
	testAccessSecret  = "k3J9pQ7wZx2Lm8Rt5Vb1Nc4Hy6Df0Gs-access-test"
	testRefreshSecret = "Qw8Er5Ty2Ui9Op1As4Df7Gh0Jk3Lz-refresh-test"
)

// baseEnv sets the minimum environment NewConfig needs in development.
func baseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://app:pw@localhost:5432/app")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("JWT_ACCESS_SECRET", testAccessSecret)
	t.Setenv("JWT_REFRESH_SECRET", testRefreshSecret)
	t.Setenv("PAYMENT_GATEWAY", "stripe")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_abc")
	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_abc")
}

func TestNewConfig_DevelopmentDefaults(t *testing.T) {
	baseEnv(t)
	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.Auth.RequireEmailVerification {
		t.Error("email verification must be required by default")
	}
	if len(cfg.HTTP.CORSAllowedOrigins) != 0 {
		t.Error("CORS must be off unless origins are listed")
	}
	if !cfg.RateLimit.Enabled {
		t.Error("rate limiting must be on by default")
	}
	if cfg.HTTP.BodyLimitBytes <= 0 || cfg.HTTP.ReadTimeoutSeconds <= 0 {
		t.Error("body limit and timeouts must have positive defaults")
	}
}

func TestNewConfig_JWTSecretsFailFast(t *testing.T) {
	cases := map[string][2]string{
		"missing":     {"", testRefreshSecret},
		"short":       {"short-secret", testRefreshSecret},
		"placeholder": {"change-me-please-to-a-real-secret-value-0123456789", testRefreshSecret},
		"low entropy": {strings.Repeat("ab", 32), testRefreshSecret},
		"same":        {testAccessSecret, testAccessSecret},
	}
	for name, secrets := range cases {
		t.Run(name, func(t *testing.T) {
			baseEnv(t)
			t.Setenv("JWT_ACCESS_SECRET", secrets[0])
			t.Setenv("JWT_REFRESH_SECRET", secrets[1])
			_, err := NewConfig()
			if err == nil {
				t.Fatal("expected an error")
			}
			if secrets[0] != "" && strings.Contains(err.Error(), secrets[0]) {
				t.Fatal("the error must not echo the secret")
			}
		})
	}
}

func TestNewConfig_StripeKeysRequired(t *testing.T) {
	baseEnv(t)
	t.Setenv("STRIPE_WEBHOOK_SECRET", "")
	if _, err := NewConfig(); err == nil {
		t.Fatal("an empty webhook secret must be refused")
	}
}

func TestNewConfig_ProductionRequiresTLS(t *testing.T) {
	baseEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("SMTP_REQUIRE_TLS", "true")
	if _, err := NewConfig(); err == nil {
		t.Fatal("production must refuse redis:// without REDIS_REQUIRE_TLS=false")
	}

	t.Setenv("REDIS_URL", "rediss://localhost:6380/0")
	cfg, err := NewConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(cfg.Database.URL, "sslmode=require") {
		t.Error("production must default the database to sslmode=require")
	}
}

func TestNewConfig_RejectsWildcardCORS(t *testing.T) {
	baseEnv(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")
	if _, err := NewConfig(); err == nil {
		t.Fatal("a wildcard origin must be refused")
	}
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com/path")
	if _, err := NewConfig(); err == nil {
		t.Fatal("an origin with a path must be refused")
	}
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://App.Example.com, https://admin.example.com")
	cfg, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.HTTP.CORSAllowedOrigins) != 2 || cfg.HTTP.CORSAllowedOrigins[0] != "https://app.example.com" {
		t.Fatalf("origins not normalized: %v", cfg.HTTP.CORSAllowedOrigins)
	}
}

func TestNewConfig_ReturnOriginsDefaultToAppOrigins(t *testing.T) {
	baseEnv(t)
	t.Setenv("APP_BASE_URL", "https://api.example.com")
	t.Setenv("FRONTEND_URL", "https://app.example.com/")
	cfg, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(cfg.PaymentGateway.AllowedReturnOrigins, ",")
	if got != "https://api.example.com,https://app.example.com" {
		t.Fatalf("AllowedReturnOrigins = %q", got)
	}
}

func TestApplyDatabaseSSLMode(t *testing.T) {
	cases := []struct {
		dsn, override string
		production    bool
		want          string
	}{
		{"postgres://h/db", "", false, "postgres://h/db"},
		{"postgres://h/db", "", true, "postgres://h/db?sslmode=require"},
		{"postgres://h/db?sslmode=verify-full", "", true, "postgres://h/db?sslmode=verify-full"},
		{"postgres://h/db?sslmode=require", "disable", true, "postgres://h/db?sslmode=disable"},
		{"host=h dbname=db", "", true, "host=h dbname=db sslmode=require"},
		{"host=h sslmode=disable", "verify-full", false, "host=h sslmode=verify-full"},
	}
	for _, tc := range cases {
		got, err := applyDatabaseSSLMode(tc.dsn, tc.override, tc.production)
		if err != nil || got != tc.want {
			t.Errorf("applyDatabaseSSLMode(%q,%q,%v) = %q, %v; want %q", tc.dsn, tc.override, tc.production, got, err, tc.want)
		}
	}
	if _, err := applyDatabaseSSLMode("postgres://user:hunter2@h/db", "bogus", false); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("invalid mode must fail without echoing the DSN: %v", err)
	}
}

func TestValidateOtelEndpoint(t *testing.T) {
	if err := validateOtelEndpoint("http://collector:4318", false); err == nil {
		t.Error("plaintext OTLP must need an explicit opt-in")
	}
	if err := validateOtelEndpoint("http://collector:4318", true); err != nil {
		t.Error(err)
	}
	if err := validateOtelEndpoint("https://collector:4318", false); err != nil {
		t.Error(err)
	}
}

func TestValidateTrustedProxies(t *testing.T) {
	if err := validateTrustedProxies([]string{"10.0.0.0/8", "192.168.1.10"}); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "not-an-ip", "10.0.0.0/33"} {
		if err := validateTrustedProxies([]string{bad}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
