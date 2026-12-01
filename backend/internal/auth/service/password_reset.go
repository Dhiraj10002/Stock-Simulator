package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/otp"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/database"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type resetAccount struct {
	ID      uuid.UUID
	Version int64
}

func (s *AuthService) BeginPasswordReset(ctx context.Context, email, ip string) (string, error) {
	if s.otp == nil || database.GetDB() == nil {
		return "", otp.ErrUnavailable
	}
	email = strings.ToLower(strings.TrimSpace(email))
	// Never assume legacy addresses were verified. Reject ambiguous legacy
	// case collisions rather than recovering an arbitrary account.
	var users []model.User
	if err := database.GetDB().WithContext(ctx).Where("LOWER(TRIM(email)) = ?", email).
		Limit(2).Find(&users).Error; err != nil {
		return "", otp.ErrUnavailable
	}
	if len(users) != 1 || users[0].EmailVerifiedAt == nil {
		return s.otp.IssueDummyReset(ctx, email, ip)
	}
	payload, err := json.Marshal(resetAccount{ID: users[0].UUID, Version: users[0].AuthVersion})
	if err != nil {
		return "", otp.ErrUnavailable
	}
	return s.otp.Issue(ctx, otp.Reset, email, ip, string(payload))
}

func (s *AuthService) VerifyPasswordReset(ctx context.Context, email, id, code string) (string, error) {
	if s.otp == nil {
		return "", otp.ErrUnavailable
	}
	payload, err := s.otp.Verify(ctx, otp.Reset, email, id, code)
	if err != nil {
		return "", err
	}
	var account resetAccount
	if json.Unmarshal([]byte(payload), &account) != nil || account.ID == uuid.Nil {
		return "", otp.ErrInvalid
	}
	return s.otp.CreateResetGrant(ctx, payload)
}

// Serialize password reset with login and refresh via the same user row lock.
// Old grants cannot reset a password twice even if separately issued.
func (s *AuthService) ResetPassword(ctx context.Context, grant, password string) error {
	if s.otp == nil {
		return otp.ErrUnavailable
	}
	if err := validateNewPassword(password); err != nil {
		return err
	}
	payload, err := s.otp.ConsumeResetGrant(ctx, grant)
	if err != nil {
		return err
	}
	var account resetAccount
	if json.Unmarshal([]byte(payload), &account) != nil || account.ID == uuid.Nil {
		return otp.ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return otp.ErrUnavailable
	}
	return applyPasswordReset(ctx, database.GetDB(), account, string(hash))
}

func applyPasswordReset(ctx context.Context, db *gorm.DB, account resetAccount, passwordHash string) error {
	if db == nil {
		return otp.ErrUnavailable
	}
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var user model.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", account.ID).First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return otp.ErrInvalid
		}
		if err != nil {
			return err
		}
		if user.EmailVerifiedAt == nil || user.AuthVersion != account.Version {
			return otp.ErrInvalid
		}
		if err := tx.Model(&user).Updates(map[string]interface{}{
			"password": passwordHash, "auth_version": user.AuthVersion + 1,
		}).Error; err != nil {
			return err
		}
		return tx.Model(&model.RefreshSession{}).Where("user_uuid = ?", user.UUID).
			Updates(map[string]interface{}{
				"revoked_at": time.Now().UTC(), "retry_ciphertext": nil, "retry_until": nil, "retry_key_hash": "",
			}).Error
	})
	if errors.Is(err, otp.ErrInvalid) {
		return otp.ErrInvalid
	}
	if err != nil {
		return otp.ErrUnavailable
	}
	return nil
}
