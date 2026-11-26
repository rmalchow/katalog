package oauth

import (
	"database/sql/driver"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

// stringList maps a PostgreSQL text[] column.
type stringList []string

func (l *stringList) Scan(src any) error {
	return pgtype.NewMap().SQLScanner((*[]string)(l)).Scan(src)
}

// Value writes an array literal such as {"katalog","git:read"}.
func (l stringList) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range l {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

// Client kinds.
const (
	KindBuiltin          = "builtin"
	KindDynamic          = "dynamic"
	KindMetadataDocument = "metadata_document"
)

// Token kinds.
const (
	TokenAccess  = "access"
	TokenRefresh = "refresh"
)

type Client struct {
	db.Model
	ClientID          string
	Kind              string
	Name              string
	RedirectURIs      stringList `gorm:"column:redirect_uris"`
	MetadataFetchedAt *time.Time
}

func (Client) TableName() string { return "oauth_clients" }

type Grant struct {
	db.Model
	UserID     uuid.UUID `gorm:"type:uuid"`
	ClientID   uuid.UUID `gorm:"type:uuid"`
	Scopes     stringList
	Resource   *string
	LastUsedAt time.Time
}

func (Grant) TableName() string { return "oauth_grants" }

type AuthorizationCode struct {
	db.Model
	CodeHash      []byte
	ClientID      uuid.UUID `gorm:"type:uuid"`
	UserID        uuid.UUID `gorm:"type:uuid"`
	RedirectURI   string    `gorm:"column:redirect_uri"`
	CodeChallenge string
	Scopes        stringList
	Resource      *string
	ExpiresAt     time.Time
	UsedAt        *time.Time
	GrantID       *uuid.UUID `gorm:"type:uuid"`
}

func (AuthorizationCode) TableName() string { return "oauth_authorization_codes" }

type Token struct {
	db.Model
	GrantID   uuid.UUID `gorm:"type:uuid"`
	Kind      string
	TokenHash []byte
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (Token) TableName() string { return "oauth_tokens" }

type PersonalAccessToken struct {
	db.Model
	UserID     uuid.UUID `gorm:"type:uuid"`
	Name       string
	TokenHash  []byte
	Scopes     stringList
	ExpiresAt  time.Time
	LastUsedAt *time.Time
}

func (PersonalAccessToken) TableName() string { return "personal_access_tokens" }

// Device authorization statuses.
const (
	DevicePending  = "pending"
	DeviceApproved = "approved"
	DeviceDenied   = "denied"
	DeviceRedeemed = "redeemed"
)

// DeviceAuthorization is an RFC 8628 device authorization request. UserCode is stored normalised
// (8 letters, no dash); UserID is set when someone approves or denies it.
type DeviceAuthorization struct {
	db.Model
	DeviceCodeHash  []byte
	UserCode        string
	ClientID        uuid.UUID `gorm:"type:uuid"`
	Scopes          stringList
	Resource        *string
	Status          string
	UserID          *uuid.UUID `gorm:"type:uuid"`
	DecidedAt       *time.Time
	IntervalSeconds int
	LastPolledAt    *time.Time
	ExpiresAt       time.Time
	GrantID         *uuid.UUID `gorm:"type:uuid"`
}

func (DeviceAuthorization) TableName() string { return "oauth_device_authorizations" }
