package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/database"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func (s *AuthService) LimitCredentials(ctx context.Context, email, ip string) error {
	if !s.EmailOTPEnabled() {
		return nil
	}
	if s.otp == nil {
		return otp.ErrUnavailable
	}
	return s.otp.LimitCredentials(ctx, email, ip)
}

// Existing users must demonstrate both the current password and control of
// their stored email address. Verification never creates another wallet.
func (s *AuthService) BeginEnrollment(ctx context.Context, req dto.LoginRequest, ip string) (string, error) {
	if s.otp == nil || database.GetDB() == nil {
		return "", otp.ErrUnavailable
	}
	if err := s.LimitCredentials(ctx, req.Email, ip); err != nil {
		return "", err
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var users []model.User
	if err := database.GetDB().WithContext(ctx).Where("LOWER(TRIM(email)) = ?", email).Limit(2).Find(&users).Error; err != nil {
		return "", otp.ErrUnavailable
	}
	if len(users) != 1 || bcrypt.CompareHashAndPassword([]byte(users[0].Password), []byte(req.Password)) != nil {
		return "", otp.ErrInvalid
	}
	payload, err := json.Marshal(resetAccount{ID: users[0].UUID, Version: users[0].AuthVersion})
	if err != nil {
		return "", otp.ErrUnavailable
	}
	return s.otp.Issue(ctx, otp.Enroll, email, ip, string(payload))
}

func (s *AuthService) VerifyEnrollment(ctx context.Context, email, id, code string) error {
	if s.otp == nil || database.GetDB() == nil {
		return otp.ErrUnavailable
	}
	email = strings.ToLower(strings.TrimSpace(email))
	payload, err := s.otp.Verify(ctx, otp.Enroll, email, id, code)
	if err != nil {
		return err
	}
	var account resetAccount
	if json.Unmarshal([]byte(payload), &account) != nil || account.ID == uuid.Nil {
		return otp.ErrInvalid
	}
	result := database.GetDB().WithContext(ctx).Model(&model.User{}).
		Where("uuid = ? AND auth_version = ? AND LOWER(TRIM(email)) = ?", account.ID, account.Version, email).
		Update("email_verified_at", time.Now().UTC())
	if result.Error != nil {
		return otp.ErrUnavailable
	}
	if result.RowsAffected != 1 {
		return otp.ErrInvalid
	}
	return nil
}
