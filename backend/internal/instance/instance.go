// Package instance holds the runtime-changeable instance settings: one database row,
// seeded from configuration on first start.
package instance

import (
	"context"
	"log/slog"
	"net/http"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/downloads"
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
	// CLIVersion and InstallScript are null while the instance serves no CLI build.
	CLIVersion    *string `json:"cliVersion"`
	InstallScript *string `json:"installScript"`
	URLs          urls    `json:"urls"`
}

// Handler serves GET /api/v1/instance, the public part of the settings.
func Handler(gdb *gorm.DB, cliInstall, publicURL, adminURL string, store downloads.Store) http.Handler {
	script := publicURL + "/install.sh"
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
		p := public{
			Name: s.Name, PasswordAuth: s.PasswordAuth, SelfSignup: s.SelfSignup,
			Legal:      legal{Imprint: s.ImprintURL, Privacy: s.PrivacyURL},
			CLIInstall: cliInstall, URLs: u,
		}
		rel, err := store.Current()
		if err != nil {
			slog.Error("instance: no current CLI build", "err", err)
		}
		if rel != nil {
			p.CLIVersion, p.InstallScript = &rel.Version, &script
		}
		httpx.WriteJSON(w, http.StatusOK, p)
	})
}
