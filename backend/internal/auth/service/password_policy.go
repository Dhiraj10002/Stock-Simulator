package service

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var ErrPasswordPolicy = errors.New("Use 8–32 characters, at most 72 UTF-8 bytes, and avoid common passwords")

// Keep bcrypt's explicit byte limit; never silently truncate a password.
// A short local denylist blocks obvious choices, not every compromised password.
func validateNewPassword(password string) error {
	length := utf8.RuneCountInString(password)
	if !utf8.ValidString(password) || length < 8 || length > 32 || len(password) > 72 {
		return ErrPasswordPolicy
	}
	p := strings.ToLower(strings.TrimSpace(password))
	switch p {
	case "", "password", "password1", "password123", "password1234", "12345678", "123456789", "1234567890", "qwerty123", "qwertyuiop", "admin123", "admin1234", "iloveyou", "welcome123", "letmein123", "stock123", "stock1234":
		return ErrPasswordPolicy
	}
	for i := 1; i <= len(p)/2; i++ {
		if len(p)%i == 0 && strings.Repeat(p[:i], len(p)/i) == p && i <= 3 {
			return ErrPasswordPolicy
		}
	}
	return nil
}
