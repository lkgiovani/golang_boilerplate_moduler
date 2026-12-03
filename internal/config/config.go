package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// EnvProduction is the APP_ENV value that turns on the strict defaults.
const EnvProduction = "production"

type AppConfig struct {
	ServiceName string
	Port        int
	Env         string
	Version     string
	BaseURL     string
	// FrontendURL is the base of the links sent by email (confirm email,
	// reset password). It defaults to BaseURL.
	FrontendURL string
}

// IsProduction reports whether the strict production defaults apply.
func (c AppConfig) IsProduction() bool { return c.Env == EnvProduction }

type DatabaseConfig struct {
	URL            string
	MaxConnections int
}

type LoggerConfig struct {
	Level string
}

type OtelConfig struct {
	Endpoint string
	Protocol string
	// Insecure allows a plaintext (http://) OTLP endpoint.
	Insecure bool
	// TraceSampleRatio is the fraction of root traces that is sampled (0..1).
	TraceSampleRatio float64
}

type RedisConfig struct {
	URL string
}

type EmailConfig struct {
	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	FromAddress  string
	FromName     string
	// RequireTLS refuses to send mail over a connection that is not encrypted.
	RequireTLS bool
	// TimeoutSeconds bounds the whole SMTP exchange (dial included).
	TimeoutSeconds int
}

type JWTConfig struct {
	AccessSecret  string
	RefreshSecret string
	AccessExpiry  int // minutes
	RefreshExpiry int // days
	Issuer        string
}

// AuthConfig holds the sign-in policy.
type AuthConfig struct {
	// RequireEmailVerification withholds sessions until the email is confirmed.
	RequireEmailVerification bool
}

// HTTPConfig holds the limits and the trust boundaries of the HTTP server.
type HTTPConfig struct {
	// CORSAllowedOrigins is the exact list of origins allowed to call the API
	// from a browser. Empty means no cross-origin access.
	CORSAllowedOrigins []string
	// TrustedProxies are the addresses (IP or CIDR) allowed to set
	// X-Forwarded-For. Empty means the socket address is the client address.
	TrustedProxies      []string
	BodyLimitBytes      int
	ReadTimeoutSeconds  int
	WriteTimeoutSeconds int
	IdleTimeoutSeconds  int
}

// RateLimitConfig holds the request budgets. Windows are fixed: one minute
// for the per-address budgets, fifteen minutes for the per-account budget.
type RateLimitConfig struct {
	Enabled bool
	// GlobalMax is the budget of one address over every route, per minute.
	GlobalMax int
	// AuthMax is the budget of one address on each credential route, per minute.
	AuthMax int
	// AccountMax is the budget of one account (email) on each credential
	// route, per fifteen minutes.
	AccountMax int
}

type StripeConfig struct {
	SecretKey     string
	WebhookSecret string
}

type PaymentGatewayConfig struct {
	Name string // "stripe" (default) | future: "mercadopago" | "asaas"
	// AllowedReturnOrigins are the origins a checkout or billing portal may
	// send the user back to.
	AllowedReturnOrigins []string
}

type Config struct {
	App            AppConfig
	Database       DatabaseConfig
	Logger         LoggerConfig
	Otel           OtelConfig
	Redis          RedisConfig
	Email          EmailConfig
	JWT            JWTConfig
	Auth           AuthConfig
	HTTP           HTTPConfig
	RateLimit      RateLimitConfig
	Stripe         StripeConfig
	PaymentGateway PaymentGatewayConfig
}

// stripeGatewayName is the PAYMENT_GATEWAY value that requires the Stripe keys.
const stripeGatewayName = "stripe"

func NewConfig() (*Config, error) {
	env := getEnvOrDefault("APP_ENV", EnvProduction)
	production := env == EnvProduction

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	dbURL, err := applyDatabaseSSLMode(dbURL, os.Getenv("DATABASE_SSLMODE"), production)
	if err != nil {
		return nil, err
	}

	redisURL := getEnvOrDefault("REDIS_URL", "redis://localhost:6379/0")
	redisRequireTLS, err := getBool("REDIS_REQUIRE_TLS", production)
	if err != nil {
		return nil, err
	}
	if err := validateRedisURL(redisURL, redisRequireTLS); err != nil {
		return nil, err
	}

	port, err := getInt("PORT", 3000)
	if err != nil {
		return nil, err
	}
	maxConn, err := getInt("DATABASE_MAX_CONNECTIONS", 10)
	if err != nil {
		return nil, err
	}
	smtpPort, err := getInt("SMTP_PORT", 1025)
	if err != nil {
		return nil, err
	}
	smtpTimeout, err := getPositiveInt("SMTP_TIMEOUT_SEC", 10)
	if err != nil {
		return nil, err
	}
	smtpRequireTLS, err := getBool("SMTP_REQUIRE_TLS", production)
	if err != nil {
		return nil, err
	}
	accessExpiry, err := getPositiveInt("JWT_ACCESS_EXPIRY_MIN", 15)
	if err != nil {
		return nil, err
	}
	refreshExpiry, err := getPositiveInt("JWT_REFRESH_EXPIRY_DAYS", 7)
	if err != nil {
		return nil, err
	}

	accessSecret := os.Getenv("JWT_ACCESS_SECRET")
	refreshSecret := os.Getenv("JWT_REFRESH_SECRET")
	if err := validateJWTSecrets(accessSecret, refreshSecret); err != nil {
		return nil, err
	}

	requireEmailVerification, err := getBool("REQUIRE_EMAIL_VERIFICATION", true)
	if err != nil {
		return nil, err
	}

	baseURL := getEnvOrDefault("APP_BASE_URL", "http://localhost:3000")
	baseOrigin, err := originOf(baseURL)
	if err != nil {
		return nil, fmt.Errorf("APP_BASE_URL: %w", err)
	}
	frontendURL := strings.TrimRight(getEnvOrDefault("FRONTEND_URL", baseURL), "/")
	frontendOrigin, err := originOf(frontendURL)
	if err != nil {
		return nil, fmt.Errorf("FRONTEND_URL: %w", err)
	}

	corsOrigins, err := getOrigins("CORS_ALLOWED_ORIGINS", nil)
	if err != nil {
		return nil, err
	}
	returnOrigins, err := getOrigins("ALLOWED_RETURN_ORIGINS", uniqueStrings(baseOrigin, frontendOrigin))
	if err != nil {
		return nil, err
	}

	trustedProxies := getList("TRUSTED_PROXIES")
	if err := validateTrustedProxies(trustedProxies); err != nil {
		return nil, err
	}

	bodyLimit, err := getPositiveInt("HTTP_BODY_LIMIT_BYTES", 1<<20)
	if err != nil {
		return nil, err
	}
	readTimeout, err := getPositiveInt("HTTP_READ_TIMEOUT_SEC", 15)
	if err != nil {
		return nil, err
	}
	writeTimeout, err := getPositiveInt("HTTP_WRITE_TIMEOUT_SEC", 30)
	if err != nil {
		return nil, err
	}
	idleTimeout, err := getPositiveInt("HTTP_IDLE_TIMEOUT_SEC", 60)
	if err != nil {
		return nil, err
	}

	rateLimitEnabled, err := getBool("RATE_LIMIT_ENABLED", true)
	if err != nil {
		return nil, err
	}
	globalMax, err := getPositiveInt("RATE_LIMIT_GLOBAL_MAX", 300)
	if err != nil {
		return nil, err
	}
	authMax, err := getPositiveInt("RATE_LIMIT_AUTH_MAX", 10)
	if err != nil {
		return nil, err
	}
	accountMax, err := getPositiveInt("RATE_LIMIT_ACCOUNT_MAX", 10)
	if err != nil {
		return nil, err
	}

	otelEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	otelInsecure, err := getBool("OTEL_EXPORTER_OTLP_INSECURE", false)
	if err != nil {
		return nil, err
	}
	if err := validateOtelEndpoint(otelEndpoint, otelInsecure); err != nil {
		return nil, err
	}
	sampleRatio, err := getRatio("OTEL_TRACES_SAMPLER_ARG", 1)
	if err != nil {
		return nil, err
	}

	gatewayName := getEnvOrDefault("PAYMENT_GATEWAY", stripeGatewayName)
	stripe := StripeConfig{
		SecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		WebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
	}
	if gatewayName == stripeGatewayName {
		if err := validateStripe(stripe); err != nil {
			return nil, err
		}
	}

	return &Config{
		App: AppConfig{
			ServiceName: getEnvOrDefault("SERVICE_NAME", "boilerplate-api"),
			Port:        port,
			Env:         env,
			Version:     "0.1.0",
			BaseURL:     strings.TrimRight(baseURL, "/"),
			FrontendURL: frontendURL,
		},
		Database: DatabaseConfig{
			URL:            dbURL,
			MaxConnections: maxConn,
		},
		Logger: LoggerConfig{
			Level: getEnvOrDefault("LOG_LEVEL", "error"),
		},
		Otel: OtelConfig{
			Endpoint:         otelEndpoint,
			Protocol:         getEnvOrDefault("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"),
			Insecure:         otelInsecure,
			TraceSampleRatio: sampleRatio,
		},
		Redis: RedisConfig{
			URL: redisURL,
		},
		Email: EmailConfig{
			SMTPHost:       getEnvOrDefault("SMTP_HOST", "localhost"),
			SMTPPort:       smtpPort,
			SMTPUser:       getEnvOrDefault("SMTP_USER", ""),
			SMTPPassword:   getEnvOrDefault("SMTP_PASSWORD", ""),
			FromAddress:    getEnvOrDefault("EMAIL_FROM", "noreply@example.com"),
			FromName:       getEnvOrDefault("EMAIL_FROM_NAME", "SaaS Boilerplate"),
			RequireTLS:     smtpRequireTLS,
			TimeoutSeconds: smtpTimeout,
		},
		JWT: JWTConfig{
			AccessSecret:  accessSecret,
			RefreshSecret: refreshSecret,
			AccessExpiry:  accessExpiry,
			RefreshExpiry: refreshExpiry,
			Issuer:        getEnvOrDefault("JWT_ISSUER", "saas-boilerplate"),
		},
		Auth: AuthConfig{
			RequireEmailVerification: requireEmailVerification,
		},
		HTTP: HTTPConfig{
			CORSAllowedOrigins:  corsOrigins,
			TrustedProxies:      trustedProxies,
			BodyLimitBytes:      bodyLimit,
			ReadTimeoutSeconds:  readTimeout,
			WriteTimeoutSeconds: writeTimeout,
			IdleTimeoutSeconds:  idleTimeout,
		},
		RateLimit: RateLimitConfig{
			Enabled:    rateLimitEnabled,
			GlobalMax:  globalMax,
			AuthMax:    authMax,
			AccountMax: accountMax,
		},
		Stripe: stripe,
		PaymentGateway: PaymentGatewayConfig{
			Name:                 gatewayName,
			AllowedReturnOrigins: returnOrigins,
		},
	}, nil
}

func getEnvOrDefault(key, defaultValue string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultValue
}

func getInt(key string, defaultValue int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid number: %w", key, err)
	}
	return n, nil
}

func getPositiveInt(key string, defaultValue int) (int, error) {
	n, err := getInt(key, defaultValue)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}
	return n, nil
}

func getBool(key string, defaultValue bool) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue, nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", key)
	}
	return b, nil
}

func getRatio(key string, defaultValue float64) (float64, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return defaultValue, nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || f < 0 || f > 1 {
		return 0, fmt.Errorf("%s must be a number between 0 and 1", key)
	}
	return f, nil
}

// getList reads a comma-separated list, dropping blanks.
func getList(key string) []string {
	var out []string
	for _, item := range strings.Split(os.Getenv(key), ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// getOrigins reads a comma-separated list of origins (scheme://host[:port]).
// A wildcard is rejected: the list is an allowlist.
func getOrigins(key string, defaultValue []string) ([]string, error) {
	items := getList(key)
	if len(items) == 0 {
		return defaultValue, nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if strings.Contains(item, "*") {
			return nil, fmt.Errorf("%s must list exact origins, wildcards are not allowed", key)
		}
		origin, err := originOf(item)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		if origin != strings.ToLower(strings.TrimRight(item, "/")) {
			return nil, fmt.Errorf("%s: %q must be an origin (scheme://host[:port]) without a path", key, item)
		}
		out = append(out, origin)
	}
	return uniqueStrings(out...), nil
}

// originOf returns scheme://host[:port] of an absolute http(s) URL.
func originOf(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%q is not a valid URL", raw)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("%q must be an absolute http(s) URL without credentials", raw)
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}

func uniqueStrings(items ...string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
