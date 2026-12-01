package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/config"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/testutil"
	"github.com/google/uuid"
)

type testOTPSender struct {
	code string
	sent int
}

func (s *testOTPSender) SendOTP(_ context.Context, _, _, code string) error {
	s.code = code
	s.sent++
	return nil
}

func TestEmailOTPAccountLifecycle(t *testing.T) {
	db := testutil.RequireDisposableDB(t)
	client := testutil.RequireDisposableRedis(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := &config.Config{
		JWTSecret: "test-only-secret-0123456789abcdef", EmailOTPEnabled: true,
		InitialVirtualBalancePaise: 100000000,
	}
	s := New(cfg)
	sender := &testOTPSender{}
	var err error
	s.otp, err = otp.New(client, sender, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	email := uuid.NewString() + "@example.test"
	ip := uuid.NewString()
	req := dto.RegisterRequest{Name: "OTP test", Email: email, Password: "river stone 873"}
	id, err := s.BeginSignup(ctx, req, ip)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.User{}).Where("email = ?", email).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("account created before email verification: %d %v", count, err)
	}
	code := sender.code
	if err := s.VerifySignup(ctx, email, id, code); err != nil {
		t.Fatal(err)
	}
	var user model.User
	if err := db.Where("email = ?", email).First(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var wallet model.Wallet
		if db.Where("user_uuid = ?", user.UUID).First(&wallet).Error == nil {
			db.Where("wallet_uuid = ?", wallet.UUID).Delete(&model.WalletTransaction{})
			db.Delete(&wallet)
		}
		db.Where("user_uuid = ?", user.UUID).Delete(&model.RefreshSession{})
		db.Unscoped().Delete(&user)
	})
	if user.EmailVerifiedAt == nil {
		t.Fatal("missing verification timestamp")
	}
	if err := s.VerifySignup(ctx, email, id, code); !errors.Is(err, otp.ErrInvalid) {
		t.Fatalf("signup OTP reuse: %v", err)
	}
	var wallet model.Wallet
	if err := db.Where("user_uuid = ?", user.UUID).First(&wallet).Error; err != nil || wallet.CashBalancePaise != cfg.InitialVirtualBalancePaise {
		t.Fatalf("wallet provisioning: %v", err)
	}
	if err := db.Model(&model.WalletTransaction{}).Where("wallet_uuid = ?", wallet.UUID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("initial ledger entries: %d %v", count, err)
	}
	resetID, err := s.BeginPasswordReset(ctx, email, ip)
	if err != nil {
		t.Fatal(err)
	}
	grant, err := s.VerifyPasswordReset(ctx, email, resetID, sender.code)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(ctx, grant, "short"); !errors.Is(err, ErrPasswordPolicy) {
		t.Fatalf("weak password validation: %v", err)
	}
	if err := s.ResetPassword(ctx, grant, "new forest moon 982"); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetPassword(ctx, grant, "another forest 927"); !errors.Is(err, otp.ErrInvalid) {
		t.Fatalf("reset grant reuse: %v", err)
	}
	if _, err := s.Login(dto.LoginRequest{Email: email, Password: req.Password}); err == nil {
		t.Fatal("old password still works")
	}
	if _, err := s.Login(dto.LoginRequest{Email: email, Password: "new forest moon 982"}); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyEmailEnrollmentRequiresPasswordAndOTP(t *testing.T) {
	db := testutil.RequireDisposableDB(t)
	client := testutil.RequireDisposableRedis(t)
	ctx := context.Background()
	cfg := &config.Config{JWTSecret: "test-only-secret-0123456789abcdef", EmailOTPEnabled: true, InitialVirtualBalancePaise: 100000000}
	s := New(cfg)
	sender := &testOTPSender{}
	var err error
	s.otp, err = otp.New(client, sender, uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	email := uuid.NewString() + "@example.test"
	password := "forest river 846"
	if err := s.Register(dto.RegisterRequest{Name: "Legacy user", Email: email, Password: password}); err != nil {
		t.Fatal(err)
	}
	var user model.User
	if err := db.Where("email = ?", email).First(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		var wallet model.Wallet
		if db.Where("user_uuid = ?", user.UUID).First(&wallet).Error == nil {
			db.Where("wallet_uuid = ?", wallet.UUID).Delete(&model.WalletTransaction{})
			db.Delete(&wallet)
		}
		db.Unscoped().Delete(&user)
	})
	ip := uuid.NewString()
	if _, err := s.BeginPasswordReset(ctx, email, ip); err != nil || sender.sent != 0 {
		t.Fatalf("unverified account must not get a recovery code: %v", err)
	}
	if _, err := s.BeginEnrollment(ctx, dto.LoginRequest{Email: email, Password: "wrong password"}, ip); !errors.Is(err, otp.ErrInvalid) {
		t.Fatalf("wrong password enrollment: %v", err)
	}
	id, err := s.BeginEnrollment(ctx, dto.LoginRequest{Email: email, Password: password}, ip)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyEnrollment(ctx, email, id, sender.code); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&user, user.ID).Error; err != nil || user.EmailVerifiedAt == nil {
		t.Fatalf("legacy account not verified: %v", err)
	}
	var count int64
	if err := db.Model(&model.Wallet{}).Where("user_uuid = ?", user.UUID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("duplicate wallets: %d %v", count, err)
	}
}
