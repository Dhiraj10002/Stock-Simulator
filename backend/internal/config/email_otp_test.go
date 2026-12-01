package config

import (
	"strings"
	"testing"
)

func TestEmailOTPConfiguration(t *testing.T) {
	cfg := &Config{}
	if err := cfg.ValidateEmailOTP(); err != nil {
		t.Fatal(err)
	}
	cfg.EmailOTPEnabled = true
	if err := cfg.ValidateEmailOTP(); err == nil {
		t.Fatal("enabled OTP must require credentials")
	}
	cfg.BrevoAPIKey = "test-api-key"
	cfg.EmailFromAddress = "noreply@example.com"
	cfg.EmailFromName = "Stock Simulator"
	cfg.OTPSecret = strings.Repeat("ab", 32)
	if err := cfg.ValidateEmailOTP(); err == nil {
		t.Fatal("repeated byte secret must be rejected")
	}
	cfg.OTPSecret = strings.Repeat("abcd", 16)
	if err := cfg.ValidateEmailOTP(); err != nil {
		t.Fatal(err)
	}
	cfg.JWTSecret = cfg.OTPSecret
	if err := cfg.ValidateEmailOTP(); err == nil {
		t.Fatal("OTP secret must not equal JWT secret")
	}
}
