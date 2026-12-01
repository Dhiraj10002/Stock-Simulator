package otp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// A grant is purpose-specific, high entropy and single-use. Redis stores only
// the HMAC of the bearer grant and server-controlled account/version payload.
func (s *Service) CreateResetGrant(ctx context.Context, payload string) (string, error) {
	if payload == "" || len(payload) > 4096 {
		return "", ErrInvalid
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", ErrUnavailable
	}
	grant := hex.EncodeToString(secret[:])
	key := "authotp:reset-grant:" + s.digest("reset-grant", grant)
	ok, err := s.redis.SetNX(ctx, key, payload, 5*time.Minute).Result()
	if err != nil || !ok {
		return "", ErrUnavailable
	}
	return grant, nil
}

func (s *Service) ConsumeResetGrant(ctx context.Context, grant string) (string, error) {
	if len(grant) != 64 {
		return "", ErrInvalid
	}
	if _, err := hex.DecodeString(grant); err != nil {
		return "", ErrInvalid
	}
	key := "authotp:reset-grant:" + s.digest("reset-grant", grant)
	payload, err := s.redis.GetDel(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrInvalid
	}
	if err != nil {
		return "", ErrUnavailable
	}
	return payload, nil
}
