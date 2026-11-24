package usersproviders

import (
	"golang_boilerplate_module/internal/modules/users/usersdomain/usersprovider"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// BcryptPasswordHasher implements usersprovider.PasswordHasher with bcrypt.
type BcryptPasswordHasher struct{}

func NewBcryptPasswordHasher() usersprovider.PasswordHasher {
	return BcryptPasswordHasher{}
}

func (BcryptPasswordHasher) Hash(plain string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func (BcryptPasswordHasher) Matches(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
