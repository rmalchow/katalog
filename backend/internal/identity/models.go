// Package identity holds users, sign-in and sessions.
package identity

import (
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

type Role string

const (
	RoleAdmin Role = "admin"
	RoleUser  Role = "user"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

type Visibility string

const (
	VisibilityPublic   Visibility = "public"
	VisibilitySignedIn Visibility = "signed_in"
	VisibilityPrivate  Visibility = "private"
)

// Email token purposes.
const (
	PurposeVerifyEmail   = "verify_email"
	PurposeResetPassword = "reset_password"
)

// User: Email, PasswordHash, EmailVerifiedAt and ProfileVisibility are NULL-able.
type User struct {
	db.Model
	Handle            string
	Email             *string
	EmailVerifiedAt   *time.Time
	DisplayName       string
	Tagline           string
	PasswordHash      *string
	Role              Role
	Status            Status
	ProfileVisibility *Visibility
	ShowActivity      bool `gorm:"default:true"` // activity on the profile; the column defaults to true
}

func (User) TableName() string { return "users" }

type OIDCIdentity struct {
	db.Model
	UserID   uuid.UUID `gorm:"type:uuid"`
	Provider string
	Subject  string
	Email    string
}

func (OIDCIdentity) TableName() string { return "oidc_identities" }

type Session struct {
	db.Model
	UserID    uuid.UUID `gorm:"type:uuid"`
	TokenHash []byte
	ExpiresAt time.Time
}

func (Session) TableName() string { return "sessions" }

type EmailToken struct {
	db.Model
	UserID    uuid.UUID `gorm:"type:uuid"`
	Purpose   string
	TokenHash []byte
	Email     string
	ExpiresAt time.Time
}

func (EmailToken) TableName() string { return "email_tokens" }
