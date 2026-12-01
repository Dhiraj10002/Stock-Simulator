package otp

import "context"

import "github.com/redis/go-redis/v9"

// Both dimensions are checked before consuming an attempt; Redis failure
// must not bypass the login throttle when email OTP is enabled.
var credentialLimitScript = redis.NewScript(
	"if tonumber(redis.call('GET', KEYS[1]) or '0') >= 10 or tonumber(redis.call('GET', KEYS[2]) or '0') >= 60 then return 0 end\n" +
		"for i = 1, 2 do if redis.call('INCR', KEYS[i]) == 1 then redis.call('EXPIRE', KEYS[i], 300) end end\n" +
		"return 1",
)

func (s *Service) LimitCredentials(ctx context.Context, email, ip string) error {
	if ip == "" || len(ip) > 128 || len(email) > 255 {
		return ErrInvalid
	}
	keys := []string{"authotp:credential:email:" + s.digest("credential-email", normalizeEmail(email)), "authotp:credential:ip:" + s.digest("credential-ip", ip)}
	allowed, err := credentialLimitScript.Run(ctx, s.redis, keys).Int()
	if err != nil {
		return ErrUnavailable
	}
	if allowed != 1 {
		return ErrLimited
	}
	return nil
}
