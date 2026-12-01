package service

import (
	"strings"
	"testing"
)

func TestNewPasswordPolicy(t *testing.T) {
	for _, password := range []string{"12345678", "password", "abcdefg", "aaaaaaaa", "abcabcabc", strings.Repeat("x", 33), strings.Repeat("🔒", 19)} {
		if validateNewPassword(password) == nil {
			t.Errorf("unexpectedly accepted invalid password: %q", password)
		}
	}
	for _, password := range []string{"g7mR9v2Q", "river stone lantern", strings.Repeat("🔒a", 10)} {
		if err := validateNewPassword(password); err != nil {
			t.Errorf("unexpected rejection: %v", err)
		}
	}
}
