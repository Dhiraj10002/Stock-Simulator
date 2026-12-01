package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"

	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/dto"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/auth/token"
	"github.com/Dhiraj10002/Stock-Simulator/backend/internal/model"
	"golang.org/x/crypto/bcrypt"
)

func (s *AuthService) Login(req dto.LoginRequest) (*dto.LoginResponse, error) {

	user, err := s.repo.FindByEmail(req.Email)
	if errors.Is(err, gorm.ErrRecordNotFound) && req.Email != strings.ToLower(strings.TrimSpace(req.Email)) {
		user, err = s.repo.FindByEmail(strings.ToLower(strings.TrimSpace(req.Email)))
	}
	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	err = bcrypt.CompareHashAndPassword(
		[]byte(user.Password),
		[]byte(req.Password),
	)

	if err != nil {
		return nil, errors.New("invalid credentials")
	}

	var result dto.LoginResponse
	err = database.GetDB().Transaction(func(tx *gorm.DB) error {
		var owner model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("uuid = ?", user.UUID).First(&owner).Error; err != nil {
			return err
		}
		// A reset may have occurred while bcrypt was running.
		if owner.Password != user.Password || owner.AuthVersion != user.AuthVersion {
			return errors.New("invalid credentials")
		}
		var err error
		result.AccessToken, err = token.GenerateAccessToken(s.cfg.JWTSecret, owner.UUID.String(), owner.AuthVersion)
		if err != nil {
			return err
		}
		result.RefreshToken, err = token.GenerateRefreshToken(s.cfg.JWTSecret, owner.UUID.String(), owner.AuthVersion)
		if err != nil {
			return err
		}
		claims, err := token.Parse(s.cfg.JWTSecret, result.RefreshToken)
		if err != nil {
			return err
		}
		return tx.Create(&model.RefreshSession{
			UserUUID: owner.UUID, TokenHash: hashToken(result.RefreshToken),
			JTI: claims.ID, ExpiresAt: claims.ExpiresAt.Time,
		}).Error
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func hashToken(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
