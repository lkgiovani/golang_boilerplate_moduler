package usersdomain

import "strings"

// commonPasswords holds widely used passwords that meet the length rule.
// They are the first guesses of any credential stuffing list.
var commonPasswords = map[string]bool{}

func init() {
	for _, p := range []string{
		"12345678", "123456789", "1234567890", "12345678910", "123123123", "11111111", "00000000",
		"87654321", "88888888", "99999999", "12341234", "11223344", "1q2w3e4r", "1qaz2wsx",
		"password", "password1", "password12", "password123", "passw0rd", "p@ssw0rd", "p@ssword",
		"qwertyui", "qwerty123", "qwertyuiop", "qwerty12", "asdfghjk", "asdfghjkl", "zxcvbnm1",
		"iloveyou", "iloveyou1", "sunshine", "princess", "football", "baseball", "superman",
		"starwars", "welcome1", "welcome123", "trustno1", "letmein1", "abcd1234", "abc12345",
		"abcdefgh", "aaaaaaaa", "changeme", "computer", "internet", "whatever", "dragon12",
		"monkey123", "master12", "admin123", "administrator", "senha123", "senha1234",
		"mudar123", "brasil123", "flamengo", "corinthians", "palmeiras",
	} {
		commonPasswords[p] = true
	}
}

// isCommonPassword compares case-insensitively.
func isCommonPassword(plain string) bool {
	return commonPasswords[strings.ToLower(plain)]
}
