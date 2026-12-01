package otp

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/testutil"
	"github.com/google/uuid"
)

type captureSender struct {
	code string
}

func (s *captureSender) SendOTP(_ context.Context, _, _, code string) error {
	s.code = code
	return nil
}

func TestRedisOTPAndGrantLifecycle(t *testing.T) {
	client := testutil.RequireDisposableRedis(t)
	ctx := context.Background()
	sender := &captureSender{}
	s, err := New(client, sender, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	email := uuid.NewString() + "@example.test"
	ip := uuid.NewString()
	id, err := s.Issue(ctx, Signup, email, ip, "server-owned data")
	if err != nil {
		t.Fatal(err)
	}
	code := sender.code
	if code == "" {
		t.Fatal("missing email code")
	}
	if _, err := s.Issue(ctx, Signup, email, ip, "replacement"); !errors.Is(err, ErrLimited) {
		t.Fatalf("resend cooldown: %v", err)
	}
	if _, err := s.Verify(ctx, Reset, email, id, code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("purpose isolation: %v", err)
	}
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if payload, err := s.Verify(ctx, Signup, email, id, code); err == nil && payload == "server-owned data" {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatalf("successful verifications: %d", successes.Load())
	}
	resetID, err := s.Issue(ctx, Reset, email, ip, "account-version")
	if err != nil {
		t.Fatal(err)
	}
	wrong := "000000"
	if sender.code == wrong {
		wrong = "111111"
	}
	for i := 0; i < 5; i++ {
		if _, err := s.Verify(ctx, Reset, email, resetID, wrong); !errors.Is(err, ErrInvalid) {
			t.Fatalf("wrong code: %v", err)
		}
	}
	if _, err := s.Verify(ctx, Reset, email, resetID, sender.code); !errors.Is(err, ErrInvalid) {
		t.Fatalf("attempt cap: %v", err)
	}
	grant, err := s.CreateResetGrant(ctx, "account-version")
	if err != nil {
		t.Fatal(err)
	}
	if payload, err := s.ConsumeResetGrant(ctx, grant); err != nil || payload != "account-version" {
		t.Fatalf("grant consumption: %v", err)
	}
	if _, err := s.ConsumeResetGrant(ctx, grant); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant reuse: %v", err)
	}
	expiring, err := s.CreateResetGrant(ctx, "account-version")
	if err != nil {
		t.Fatal(err)
	}
	key := "authotp:reset-grant:" + s.digest("reset-grant", expiring)
	if err := client.Expire(ctx, key, time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	// Redis EXPIRE uses seconds; a subsecond duration rounds to one second.
	if err := client.PExpireAt(ctx, key, time.Now().Add(-time.Second)).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConsumeResetGrant(ctx, expiring); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant expiry: %v", err)
	}
}
