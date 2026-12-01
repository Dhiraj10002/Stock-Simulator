// Package otp provides purpose-bound, one-time email challenges backed by Redis.
// It is intentionally independent of HTTP handlers and account provisioning.
package otp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/redis/go-redis/v9"
)

const (
	Signup = "signup"
	Reset  = "reset"
	Enroll = "enroll"
)

var (
	ErrLimited     = errors.New("too many verification requests; try again later")
	ErrInvalid     = errors.New("invalid or expired verification code")
	ErrUnavailable = errors.New("verification temporarily unavailable")
)

type Sender interface {
	SendOTP(ctx context.Context, email, purpose, code string) error
}

type Service struct {
	redis  *redis.Client
	sender Sender
	secret []byte
}

func New(client *redis.Client, sender Sender, secret string) (*Service, error) {
	if client == nil || sender == nil || len(secret) < 32 {
		return nil, errors.New("OTP requires Redis, email sender and at least 32 secret bytes")
	}
	return &Service{redis: client, sender: sender, secret: []byte(secret)}, nil
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func randomID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (s *Service) digest(parts ...string) string {
	mac := hmac.New(sha256.New, s.secret)
	for _, part := range parts {
		fmt.Fprintf(mac, "%d:", len(part))
		mac.Write([]byte(part))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

func validPurpose(purpose string) bool {
	return purpose == Signup || purpose == Reset || purpose == Enroll
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *Service) challengeKey(purpose, email string) string {
	return "authotp:challenge:" + s.digest("challenge", purpose, email)
}

// Reserve a send, enforcing per-address and per-IP limits, a resend cooldown,
// and rolling 24-hour application quotas. Reserve 60 sends for recovery.
// The quota is charged even if provider delivery fails, to bound retries.
var issueScript = redis.NewScript(
	"local now = redis.call('TIME')\n" +
		"local t = tonumber(now[1])\n" +
		"if redis.call('EXISTS', KEYS[2]) == 1 then return 0 end\n" +
		"if tonumber(redis.call('GET', KEYS[3]) or '0') >= 5 then return 0 end\n" +
		"if tonumber(redis.call('GET', KEYS[4]) or '0') >= 20 then return 0 end\n" +
		"redis.call('ZREMRANGEBYSCORE', KEYS[5], '-inf', t - 86400)\n" +
		"redis.call('ZREMRANGEBYSCORE', KEYS[6], '-inf', t - 86400)\n" +
		"if redis.call('ZCARD', KEYS[5]) >= 280 then return 0 end\n" +
		"if ARGV[1] ~= 'reset' and redis.call('ZCARD', KEYS[6]) >= 220 then return 0 end\n" +
		"redis.call('SET', KEYS[2], '1', 'EX', 60)\n" +
		"for i = 3, 4 do if redis.call('INCR', KEYS[i]) == 1 then redis.call('EXPIRE', KEYS[i], 3600) end end\n" +
		"redis.call('ZADD', KEYS[5], t, ARGV[2]); redis.call('EXPIRE', KEYS[5], 86400)\n" +
		"if ARGV[1] ~= 'reset' then redis.call('ZADD', KEYS[6], t, ARGV[2]); redis.call('EXPIRE', KEYS[6], 86400) end\n" +
		"redis.call('DEL', KEYS[1])\n" +
		"redis.call('HSET', KEYS[1], 'id', ARGV[2], 'digest', ARGV[3], 'payload', ARGV[4], 'attempts', 0)\n" +
		"redis.call('EXPIRE', KEYS[1], 300)\n" +
		"return 1",
)

var invalidateScript = redis.NewScript(
	"if redis.call('HGET', KEYS[1], 'id') == ARGV[1] then redis.call('DEL', KEYS[1]) end; return 1",
)

var verifyScript = redis.NewScript(
	"if redis.call('HGET', KEYS[1], 'id') ~= ARGV[1] then return {0, ''} end\n" +
		"if redis.call('HGET', KEYS[1], 'digest') == ARGV[2] then\n" +
		"  local payload = redis.call('HGET', KEYS[1], 'payload'); redis.call('DEL', KEYS[1]); return {1, payload}\n" +
		"end\n" +
		"if redis.call('HINCRBY', KEYS[1], 'attempts', 1) >= 5 then redis.call('DEL', KEYS[1]) end\n" +
		"return {0, ''}",
)

// Issue sends a new OTP and returns an opaque challenge identifier, never the
// code. payload must contain only server-controlled data (e.g. a pending user
// ID or a password HASH, never a plaintext password). clientIP must come from
// the trusted proxy/peer, not arbitrary request headers. The caller validates
// the email and checks eligibility before issuing a challenge.
func (s *Service) Issue(ctx context.Context, purpose, email, clientIP, payload string) (string, error) {
	return s.issue(ctx, purpose, email, clientIP, payload, true)
}

func (s *Service) IssueDummyReset(ctx context.Context, email, clientIP string) (string, error) {
	return s.issue(ctx, Reset, email, clientIP, "", false)
}

func (s *Service) issue(ctx context.Context, purpose, email, clientIP, payload string, deliver bool) (string, error) {
	email = normalizeEmail(email)
	if !validPurpose(purpose) || email == "" || len(email) > 255 || clientIP == "" || len(clientIP) > 128 || len(payload) > 4096 {
		return "", ErrInvalid
	}
	id, err := randomID()
	if err != nil {
		return "", ErrUnavailable
	}
	code, err := randomCode()
	if err != nil {
		return "", ErrUnavailable
	}
	key := s.challengeKey(purpose, email)
	keys := []string{key, key + ":cooldown", "authotp:email:" + s.digest("email", email), "authotp:ip:" + s.digest("ip", clientIP), "authotp:quota:all", "authotp:quota:signup"}
	ok, err := issueScript.Run(ctx, s.redis, keys, purpose, id, s.digest("otp", purpose, email, id, code), payload).Int()
	if err != nil {
		return "", ErrUnavailable
	}
	if ok != 1 {
		return "", ErrLimited
	}
	if !deliver {
		return id, nil
	}
	if err := s.sender.SendOTP(ctx, email, purpose, code); err != nil {
		// Conditional deletion avoids deleting a concurrently replaced challenge.
		// If cleanup fails, the undisclosed code remains unusable by the caller.
		_ = invalidateScript.Run(ctx, s.redis, []string{key}, id).Err()
		return "", ErrUnavailable
	}
	return id, nil
}

// Verify atomically consumes the challenge on success; incorrect codes count
// toward the attempt cap. The caller must use the returned server-side payload
// and must not substitute account data from the verification request.
func (s *Service) Verify(ctx context.Context, purpose, email, id, code string) (string, error) {
	email = normalizeEmail(email)
	if !validPurpose(purpose) || email == "" || len(email) > 255 || len(id) != 32 || len(code) != 6 {
		return "", ErrInvalid
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return "", ErrInvalid
		}
	}
	result, err := verifyScript.Run(ctx, s.redis, []string{s.challengeKey(purpose, email)}, id, s.digest("otp", purpose, email, id, code)).Slice()
	if err != nil || len(result) != 2 {
		return "", ErrUnavailable
	}
	ok, _ := result[0].(int64)
	if ok != 1 {
		return "", ErrInvalid
	}
	payload, okPayload := result[1].(string)
	if !okPayload {
		return "", ErrUnavailable
	}
	return payload, nil
}
