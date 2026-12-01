package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	authmiddleware "github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/middleware"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/token"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/config"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/testutil"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestResetInvalidatesExistingCredentials(t *testing.T) {
	db := testutil.RequireDisposableDB(t)
	cfg := &config.Config{JWTSecret: "test-only-refresh-secret-0123456789abcdef"}
	s := New(cfg)
	hash, err := bcrypt.GenerateFromPassword([]byte("old-password-123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	user := model.User{UUID: uuid.New(), Name: "Recovery test", Email: uuid.NewString() + "@example.test", Password: string(hash), EmailVerifiedAt: &now}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("user_uuid = ?", user.UUID).Delete(&model.RefreshSession{})
		db.Unscoped().Delete(&user)
	})
	old, err := s.Login(dto.LoginRequest{Email: user.Email, Password: "old-password-123"})
	if err != nil {
		t.Fatal(err)
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte("new-password-456"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	account := resetAccount{ID: user.UUID, Version: user.AuthVersion}
	if err := applyPasswordReset(context.Background(), db, account, string(newHash)); err != nil {
		t.Fatal(err)
	}
	if err := applyPasswordReset(context.Background(), db, account, string(hash)); !errors.Is(err, otp.ErrInvalid) {
		t.Fatalf("stale reset grant: %v", err)
	}
	if _, err := s.Refresh(old.RefreshToken); err == nil {
		t.Fatal("old refresh token accepted")
	}
	claims, err := token.Parse(cfg.JWTSecret, old.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if authmiddleware.CheckAccountVersion(context.Background(), claims) == nil {
		t.Fatal("old access token accepted")
	}
	if _, err := s.Login(dto.LoginRequest{Email: user.Email, Password: "old-password-123"}); err == nil {
		t.Fatal("old password accepted")
	}
	current, err := s.Login(dto.LoginRequest{Email: user.Email, Password: "new-password-456"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err = token.Parse(cfg.JWTSecret, current.AccessToken)
	if err != nil || claims.AuthVersion != 1 {
		t.Fatalf("new access token version: %v", err)
	}
	if err := authmiddleware.CheckAccountVersion(context.Background(), claims); err != nil {
		t.Fatal(err)
	}
}
