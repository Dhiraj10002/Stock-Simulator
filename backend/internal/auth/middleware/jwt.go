package middleware

import (
	"context"
	"net/http"
	"errors"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/database"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/google/uuid"
	"strings"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/token"
	"github.com/Dhiraj10002/Stock-Simulator/backend/pkg/response"
	"github.com/gin-gonic/gin"
)

const UserIDKey = "user_id"

type VersionCheck func(context.Context, *token.Claims) error

// CheckAccountVersion uses the authoritative DB, not a stale cached version.
// A reset invalidates older access tokens even if OTP is subsequently disabled.
func CheckAccountVersion(ctx context.Context, claims *token.Claims) error {
	db := database.GetDB()
	id, err := uuid.Parse(claims.UserID)
	if err != nil || db == nil {
		return errors.New("account unavailable")
	}
	var user model.User
	if err := db.WithContext(ctx).Select("auth_version").Where("uuid = ?", id).First(&user).Error; err != nil {
		return err
	}
	if user.AuthVersion != claims.AuthVersion {
		return errors.New("session revoked")
	}
	return nil
}

func Authenticate(jwtSecret string, checks ...VersionCheck) gin.HandlerFunc {
	return func(c *gin.Context) {
		authorization := c.GetHeader("Authorization")
		parts := strings.Fields(authorization)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
			c.Abort()
			return
		}

		claims, err := token.Parse(jwtSecret, parts[1])
		if err != nil || claims.TokenType != "access" || claims.UserID == "" {
			response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
			c.Abort()
			return
		}

		for _, check := range checks {
			if err := check(c.Request.Context(), claims); err != nil {
				response.Error(c, http.StatusUnauthorized, "Unauthorized", nil)
				c.Abort()
				return
			}
		}
		c.Set(UserIDKey, claims.UserID)
		c.Next()
	}
}
