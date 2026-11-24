package usersprovider

// PasswordHasher hides the password hashing algorithm from the application.
type PasswordHasher interface {
	Hash(plain string) (string, error)
	// Matches reports whether plain corresponds to hash.
	Matches(hash, plain string) bool
}
