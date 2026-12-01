package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/database"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

var ErrSignupRejected = errors.New("unable to complete signup; try signing in or use another email")

type pendingSignup struct {
	Name string
	PasswordHash string
}

func (s *AuthService) ConfigureEmailOTP(client *redis.Client) error {
	if !s.cfg.EmailOTPEnabled {
		return nil
	}
	if err := s.cfg.ValidateEmailOTP(); err != nil {
		return err
	}
	sender, err := otp.NewBrevoSender(s.cfg.BrevoAPIKey, s.cfg.EmailFromAddress, s.cfg.EmailFromName)
	if err != nil {
		return err
	}
	s.otp, err = otp.New(client, sender, s.cfg.OTPSecret)
	return err
}

func (s *AuthService) EmailOTPEnabled() bool {
	return s.cfg.EmailOTPEnabled
}

// Include soft-deleted accounts and case variations. New verified signups store
// a normalized address; the existing unique index arbitrates simultaneous
// signups for the same normalized address. Legacy login remains unchanged.
func signupEmailAvailable(ctx context.Context, email string) (bool, error) {
	db := database.GetDB()
	if db == nil {
		return false, otp.ErrUnavailable
	}
	var count int64
	err := db.WithContext(ctx).Unscoped().Model(&model.User{}).
		Where("LOWER(TRIM(email)) = ?", email).Count(&count).Error
	if err != nil {
		return false, otp.ErrUnavailable
	}
	return count == 0, nil
}

func (s *AuthService) BeginSignup(ctx context.Context, req dto.RegisterRequest, clientIP string) (string, error) {
	if s.otp == nil {
		return "", otp.ErrUnavailable
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)
	if len(email) > 255 || len(req.Password) > 72 || len([]rune(req.Password)) < 6 ||
		len([]rune(req.Password)) > 32 || len([]rune(name)) < 2 || len([]rune(name)) > 100 {
		return "", ErrSignupRejected
	}
	available, err := signupEmailAvailable(ctx, email)
	if err != nil {
		return "", err
	}
	if !available {
		return "", ErrSignupRejected
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", otp.ErrUnavailable
	}
	payload, err := json.Marshal(pendingSignup{Name: name, PasswordHash: string(hash)})
	if err != nil {
		return "", otp.ErrUnavailable
	}
	return s.otp.Issue(ctx, otp.Signup, email, clientIP, string(payload))
}

// Only server-stored pending credentials are used. Account, wallet and ledger
// are committed in the existing transaction after the code is consumed.
func (s *AuthService) VerifySignup(ctx context.Context, email, id, code string) error {
	if s.otp == nil {
		return otp.ErrUnavailable
	}
	email = strings.ToLower(strings.TrimSpace(email))
	payload, err := s.otp.Verify(ctx, otp.Signup, email, id, code)
	if err != nil {
		return err
	}
	var pending pendingSignup
	if err := json.Unmarshal([]byte(payload), &pending); err != nil {
		return otp.ErrUnavailable
	}
	if _, err := bcrypt.Cost([]byte(pending.PasswordHash)); err != nil || pending.Name == "" {
		return otp.ErrUnavailable
	}
	available, err := signupEmailAvailable(ctx, email)
	if err != nil {
		return err
	}
	if !available {
		return ErrSignupRejected
	}
	now := time.Now().UTC()
	user := &model.User{Name: pending.Name, Email: email, Password: pending.PasswordHash, EmailVerifiedAt: &now}
	if err := s.repo.CreateWithInitialWallet(user, s.cfg.InitialVirtualBalancePaise); err != nil {
		return ErrSignupRejected
	}
	return nil
}
