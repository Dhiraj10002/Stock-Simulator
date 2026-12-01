package otp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func TestRandomCode(t *testing.T) {
	for i := 0; i < 100; i++ {
		code, err := randomCode()
		if err != nil || !regexp.MustCompile("^[0-9]{6}$").MatchString(code) {
			t.Fatal("expected six-digit code")
		}
	}
}

func TestDigestPurposeBinding(t *testing.T) {
	s := &Service{secret: []byte(strings.Repeat("x", 32))}
	if s.digest("otp", Signup, "a@example.com", "id", "123456") ==
		s.digest("otp", Reset, "a@example.com", "id", "123456") {
		t.Fatal("purposes must be isolated")
	}
	if s.digest("ab", "c") == s.digest("a", "bc") {
		t.Fatal("fields must be unambiguous")
	}
}

func TestBrevoSender(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("api-key") != "test-key" {
			t.Error("incorrect Brevo request")
		}
		var data map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Error(err)
		}
		if !strings.Contains(data["textContent"].(string), "123456") || data["subject"] != "Reset your Stock Simulator password" {
			t.Error("incorrect reset email")
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	sender, err := NewBrevoSender("test-key", "noreply@example.com", "Stock Simulator")
	if err != nil {
		t.Fatal(err)
	}
	sender.endpoint = server.URL
	if err := sender.SendOTP(context.Background(), "user@example.com", Reset, "123456"); err != nil {
		t.Fatal(err)
	}
}

func TestBrevoRejectsRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	sender, err := NewBrevoSender("test-key", "noreply@example.com", "Stock Simulator")
	if err != nil {
		t.Fatal(err)
	}
	sender.endpoint = server.URL
	if err := sender.SendOTP(context.Background(), "user@example.com", Signup, "123456"); err != ErrUnavailable {
		t.Fatal("expected generic delivery error")
	}
}
