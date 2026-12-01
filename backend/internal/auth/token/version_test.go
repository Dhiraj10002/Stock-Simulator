package token

import "testing"

func TestAuthVersionClaims(t *testing.T) {
	for _, v := range []int64{0, 1, 2} {
		access, err := GenerateAccessToken("test-secret", "user", v)
		if err != nil {
			t.Fatal(err)
		}
		refresh, err := GenerateRefreshToken("test-secret", "user", v)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range []string{access, refresh} {
			c, err := Parse("test-secret", raw)
			if err != nil || c.AuthVersion != v {
				t.Fatalf("version mismatch: %v", err)
			}
		}
	}
}
