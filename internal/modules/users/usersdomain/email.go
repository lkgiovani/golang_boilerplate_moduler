package usersdomain

import "strings"

// Limits of an email address (RFC 5321).
const (
	maxEmailLength     = 254
	maxEmailLocalBytes = 64
)

// NormalizeEmail validates an email address and returns its canonical form:
// trimmed and lower-cased. Accounts are stored and looked up by this form,
// so "Ana@Example.com" and "ana@example.com" are the same account.
//
// The check is deliberately strict. Addresses reach SMTP headers and
// envelopes, so line breaks, separators and blanks are rejected instead of
// escaped.
func NormalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > maxEmailLength {
		return "", InvalidEmail()
	}

	local, domain, found := strings.Cut(email, "@")
	if !found || local == "" || domain == "" || len(local) > maxEmailLocalBytes || strings.Contains(domain, "@") {
		return "", InvalidEmail()
	}
	if !validEmailLocal(local) || !validEmailDomain(domain) {
		return "", InvalidEmail()
	}
	return email, nil
}

// validEmailLocal accepts the unquoted "dot-atom" form only.
func validEmailLocal(local string) bool {
	if strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return false
	}
	for _, r := range local {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case strings.ContainsRune(".!#$%&'*+/=?^_`{|}~-", r):
		default:
			return false
		}
	}
	return true
}

// validEmailDomain accepts a host name with at least two labels.
func validEmailDomain(domain string) bool {
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			default:
				return false
			}
		}
	}
	return true
}
