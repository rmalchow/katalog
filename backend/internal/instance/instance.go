// Package instance holds the runtime-changeable instance settings: one database row,
// seeded from configuration on first start.
package instance

import (
	"context"
	"net/http"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// Settings is the single instance_settings row (the singleton column is filled by the database).
type Settings struct {
	db.Model
	Name         string
	PasswordAuth bool
	SelfSignup   bool
	ImprintURL   string
	PrivacyURL   string

	ProfileVisibility string // "public" | "signed_in" | "private"; not in the public JSON
}

func (Settings) TableName() string { return "instance_settings" }

// EnsureSeeded creates the row from seed unless one exists; an existing row is left unchanged.
func EnsureSeeded(ctx context.Context, gdb *gorm.DB, seed config.InstanceSeed) error {
	s := Settings{
		Name:         seed.Name,
		PasswordAuth: seed.PasswordAuth,
		SelfSignup:   seed.SelfSignup,
		ImprintURL:   seed.ImprintURL,
		PrivacyURL:   seed.PrivacyURL,

		ProfileVisibility: seed.ProfileVisibility,
	}
	return gdb.WithContext(ctx).
		Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "singleton"}}, DoNothing: true}).
		Create(&s).Error
}

// Get reads the settings row.
func Get(ctx context.Context, gdb *gorm.DB) (Settings, error) {
	var s Settings
	err := gdb.WithContext(ctx).First(&s).Error
	return s, err
}

type legal struct {
	Imprint string `json:"imprint"`
	Privacy string `json:"privacy"`
}

type urls struct {
	Public string  `json:"public"`
	Admin  *string `json:"admin"` // null when the admin app is not configured
}

type public struct {
	Name         string `json:"name"`
	PasswordAuth bool   `json:"passwordAuth"`
	SelfSignup   bool   `json:"selfSignup"`
	Legal        legal  `json:"legal"`
	CLIInstall   string `json:"cliInstall"`
	URLs         urls   `json:"urls"`
}

// Handler serves GET /api/v1/instance, the public part of the settings.
func Handler(gdb *gorm.DB, cliInstall, publicURL, adminURL string) http.Handler {
	u := urls{Public: publicURL}
	if adminURL != "" {
		u.Admin = &adminURL
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, err := Get(r.Context(), gdb)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, public{
			Name: s.Name, PasswordAuth: s.PasswordAuth, SelfSignup: s.SelfSignup,
			Legal:      legal{Imprint: s.ImprintURL, Privacy: s.PrivacyURL},
			CLIInstall: cliInstall, URLs: u,
		})
	})
}
