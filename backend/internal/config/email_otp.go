package config

import (
	"encoding/hex"
	"errors"
	"net/mail"
	"strings"
)

// ValidateEmailOTP keeps missing credentials from silently disabling verification.
// The feature flag must remain off until both the backend and frontend are ready.
func (c *Config) ValidateEmailOTP() error {
	if !c.EmailOTPEnabled {
		return nil
	}
	secret, err := hex.DecodeString(c.OTPSecret)
	if err != nil || len(secret) != 32 || c.OTPSecret == c.JWTSecret {
		return errors.New("OTP_SECRET must be a distinct 32-byte hex secret")
	}
	same := true
	for _, b := range secret {
		if b != secret[0] {
			same = false
			break
		}
	}
	if same {
		return errors.New("OTP_SECRET must be randomly generated")
	}
	address, err := mail.ParseAddress(c.EmailFromAddress)
	if err != nil || address.Address != c.EmailFromAddress ||
		strings.TrimSpace(c.BrevoAPIKey) == "" || strings.TrimSpace(c.EmailFromName) == "" {
		return errors.New("email OTP requires BREVO_API_KEY, EMAIL_FROM_ADDRESS and EMAIL_FROM_NAME")
	}
	return nil
}
