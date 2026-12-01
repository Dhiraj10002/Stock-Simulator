package otp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type BrevoSender struct {
	apiKey   string
	from     string
	name     string
	endpoint string
	client   *http.Client
}

func NewBrevoSender(apiKey, from, name string) (*BrevoSender, error) {
	address, err := mail.ParseAddress(from)
	if strings.TrimSpace(apiKey) == "" || err != nil || address.Address != from || strings.TrimSpace(name) == "" {
		return nil, errors.New("Brevo requires API key and verified sender address/name")
	}
	return &BrevoSender{apiKey: apiKey, from: from, name: name,
		endpoint: "https://api.brevo.com/v3/smtp/email",
		client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}}}, nil
}

func (b *BrevoSender) SendOTP(ctx context.Context, email, purpose, code string) error {
	if !validPurpose(purpose) {
		return ErrInvalid
	}
	subject := "Verify your Stock Simulator email"
	if purpose == Reset {
		subject = "Reset your Stock Simulator password"
	}
	body, err := json.Marshal(map[string]interface{}{
		"sender":      map[string]string{"name": b.name, "email": b.from},
		"to":          []map[string]string{{"email": email}},
		"subject":     subject,
		"textContent": fmt.Sprintf("Your Stock Simulator verification code is %s. It expires in 5 minutes. Never share this code. If you did not request it, ignore this email.", code),
	})
	if err != nil {
		return ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrUnavailable
	}
	req.Header.Set("api-key", b.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ErrUnavailable
	}
	return nil
}
