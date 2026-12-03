package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// MinJWTSecretBytes is the shortest signing secret accepted (HS256 = 256 bits).
const MinJWTSecretBytes = 32

// minDistinctSecretChars rejects secrets made of a few repeated characters.
const minDistinctSecretChars = 8

// placeholderSecrets are the values that shipped in the example files. They
// are public, so a deployment that still uses one of them is forgeable.
var placeholderSecrets = map[string]bool{
	"change-me-in-production-32chars!": true,
	"change-me-refresh-production-32!": true,
}

// placeholderMarkers are fragments that only show up in sample values.
var placeholderMarkers = []string{
	"change-me", "changeme", "change_me", "replace-me", "replaceme", "replace_me",
	"placeholder", "your-secret", "your_secret", "yoursecret", "secret-here", "secret_here",
	"example", "generate-a", "generate_a", "xxxxxxxx",
}

// validateJWTSecrets fails fast on signing secrets that are missing, short,
// shared between the two token types or copied from a sample file.
func validateJWTSecrets(access, refresh string) error {
	if err := validateJWTSecret("JWT_ACCESS_SECRET", access); err != nil {
		return err
	}
	if err := validateJWTSecret("JWT_REFRESH_SECRET", refresh); err != nil {
		return err
	}
	if access == refresh {
		return fmt.Errorf("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must be different")
	}
	return nil
}

func validateJWTSecret(name, secret string) error {
	if secret == "" {
		return fmt.Errorf("%s is required (generate one with: openssl rand -base64 48)", name)
	}
	if len(secret) < MinJWTSecretBytes {
		return fmt.Errorf("%s must be at least %d bytes long", name, MinJWTSecretBytes)
	}
	if isPlaceholderSecret(secret) {
		return fmt.Errorf("%s is a placeholder value: generate a random secret (openssl rand -base64 48)", name)
	}
	return nil
}

func isPlaceholderSecret(secret string) bool {
	if placeholderSecrets[secret] {
		return true
	}
	lower := strings.ToLower(secret)
	for _, marker := range placeholderMarkers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	distinct := map[rune]bool{}
	for _, r := range secret {
		distinct[r] = true
	}
	return len(distinct) < minDistinctSecretChars
}

// validateStripe refuses to start the Stripe gateway without its keys: an
// empty webhook secret would make every webhook signature forgeable.
func validateStripe(cfg StripeConfig) error {
	if cfg.SecretKey == "" {
		return fmt.Errorf("STRIPE_SECRET_KEY is required when PAYMENT_GATEWAY=%s", stripeGatewayName)
	}
	if cfg.WebhookSecret == "" {
		return fmt.Errorf("STRIPE_WEBHOOK_SECRET is required when PAYMENT_GATEWAY=%s", stripeGatewayName)
	}
	return nil
}

var databaseSSLModes = map[string]bool{
	"disable": true, "allow": true, "prefer": true, "require": true, "verify-ca": true, "verify-full": true,
}

// applyDatabaseSSLMode returns the connection string with the TLS mode to
// use. DATABASE_SSLMODE wins; otherwise the mode written in DATABASE_URL is
// kept; when neither says anything, production requires TLS.
//
// Errors never echo the connection string: it carries the password.
func applyDatabaseSSLMode(dsn, override string, production bool) (string, error) {
	if override != "" && !databaseSSLModes[override] {
		return "", fmt.Errorf("DATABASE_SSLMODE must be one of disable, allow, prefer, require, verify-ca, verify-full")
	}

	if !strings.Contains(dsn, "://") {
		return applyKeywordSSLMode(dsn, override, production), nil
	}

	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL is not a valid connection URL")
	}
	query := u.Query()
	switch {
	case override != "":
		query.Set("sslmode", override)
	case query.Get("sslmode") == "" && production:
		query.Set("sslmode", "require")
	default:
		return dsn, nil
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// applyKeywordSSLMode handles the "host=... user=..." form of a DSN.
func applyKeywordSSLMode(dsn, override string, production bool) string {
	hasMode := false
	fields := strings.Fields(dsn)
	for i, field := range fields {
		if strings.HasPrefix(field, "sslmode=") {
			hasMode = true
			if override != "" {
				fields[i] = "sslmode=" + override
			}
		}
	}
	switch {
	case hasMode && override != "":
		return strings.Join(fields, " ")
	case hasMode:
		return dsn
	case override != "":
		return dsn + " sslmode=" + override
	case production:
		return dsn + " sslmode=require"
	default:
		return dsn
	}
}

// validateRedisURL refuses a plaintext Redis connection when TLS is required.
func validateRedisURL(raw string, requireTLS bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("REDIS_URL is not a valid URL")
	}
	switch u.Scheme {
	case "rediss", "unix":
		return nil
	case "redis":
		if requireTLS {
			return fmt.Errorf("REDIS_URL must use rediss:// (TLS); set REDIS_REQUIRE_TLS=false to allow a plaintext connection")
		}
		return nil
	default:
		return fmt.Errorf("REDIS_URL must use the redis://, rediss:// or unix:// scheme")
	}
}

// validateOtelEndpoint refuses a plaintext OTLP endpoint unless it was
// explicitly allowed: telemetry carries request and user identifiers.
func validateOtelEndpoint(endpoint string, insecure bool) error {
	if endpoint == "" {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT must be an absolute URL")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if !insecure {
			return fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT uses http://; use https:// or set OTEL_EXPORTER_OTLP_INSECURE=true to allow plaintext")
		}
		return nil
	default:
		return fmt.Errorf("OTEL_EXPORTER_OTLP_ENDPOINT must use http:// or https://")
	}
}

// validateTrustedProxies checks that every entry is an IP address or a CIDR.
// A catch-all network is refused: it would let any client choose the address
// the rate limits and the audit trail see.
func validateTrustedProxies(entries []string) error {
	for _, entry := range entries {
		if strings.Contains(entry, "/") {
			_, network, err := net.ParseCIDR(entry)
			if err != nil {
				return fmt.Errorf("TRUSTED_PROXIES: %q is not a valid CIDR", entry)
			}
			if ones, _ := network.Mask.Size(); ones == 0 {
				return fmt.Errorf("TRUSTED_PROXIES: %q trusts every address; list the proxy networks instead", entry)
			}
			continue
		}
		if net.ParseIP(entry) == nil {
			return fmt.Errorf("TRUSTED_PROXIES: %q is not a valid IP address", entry)
		}
	}
	return nil
}
