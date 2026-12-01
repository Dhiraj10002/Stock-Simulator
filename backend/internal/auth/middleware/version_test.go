package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/token"
	"github.com/gin-gonic/gin"
)

func TestRevokedAccountVersionIsRejected(t *testing.T) {
	r := gin.New()
	r.GET("/", Authenticate(testSecret, func(_ context.Context, claims *token.Claims) error {
		if claims.AuthVersion != 1 {
			return errors.New("revoked")
		}
		return nil
	}), func(c *gin.Context) { c.Status(204) })
	for _, version := range []int64{0, 1} {
		raw, err := token.GenerateAccessToken(testSecret, "user", version)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer "+raw)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		expected := 401
		if version == 1 {
			expected = 204
		}
		if w.Code != expected {
			t.Fatalf("version %d status %d, want %d", version, w.Code, expected)
		}
	}
}
