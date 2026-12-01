package model

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	ID              uint      `gorm:"primaryKey"`
	UUID            uuid.UUID `gorm:"type:uuid;default:gen_random_uuid();uniqueIndex"`
	Name            string    `gorm:"size:100;not null"`
	Email           string    `gorm:"size:255;uniqueIndex;not null"`
	Password        string    `gorm:"not null" json:"-"`
	EmailVerifiedAt *time.Time
	AuthVersion     int64 `gorm:"not null;default:0" json:"-"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       gorm.DeletedAt `gorm:"index"`
}
