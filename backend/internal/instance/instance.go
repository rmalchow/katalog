// Package instance holds the runtime-changeable instance settings: one database row,
// seeded from configuration on first start.
package instance

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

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
	Public string `json:"public"`
	Admin  string `json:"admin"` // the admin app: <public>/admin (admin-path design.md Decision 3)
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
	Stats         stats   `json:"stats"`
	// AI is the disclosure block of ai.Service.PublicBlock (ai-provider design.md Decision 18);
	// omitted only when no hook is set (tests).
	AI any `json:"ai,omitempty"`
}

// Option configures Handler.
type Option func(*options)

type options struct{ ai func(context.Context) any }

// WithAI sets the hook that fills the public "ai" block.
func WithAI(f func(context.Context) any) Option { return func(o *options) { o.ai = f } }

// LearnerThreshold is the number of active accounts from which the public instance object reports
// them (landing-story design.md Decision 6): a smaller count never leaves the server.
const LearnerThreshold = 50

// statsTTL is how long one count is served before it is taken again.
const statsTTL = 5 * time.Minute

// stats is the public aggregate of the instance: one integer, no per-user data.
type stats struct {
	Learners *int64 `json:"learners"` // active accounts; null below LearnerThreshold or when counting failed
}

// statsCache keeps the last count per process for statsTTL. A failed count is not kept.
type statsCache struct {
	mu  sync.Mutex
	at  time.Time
	v   stats
	now func() time.Time
}

func (c *statsCache) get(ctx context.Context, gdb *gorm.DB) stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && c.now().Sub(c.at) < statsTTL {
		return c.v
	}
	var n int64
	if err := gdb.WithContext(ctx).Table("users").Where("status = ?", "active").Count(&n).Error; err != nil {
		slog.Error("instance: counting learners", "err", err)
		return stats{}
	}
	c.v = stats{}
	if n >= LearnerThreshold {
		c.v.Learners = &n
	}
	c.at = c.now()
	return c.v
}

// Handler serves GET /api/v1/instance, the public part of the settings.
func Handler(gdb *gorm.DB, cliInstall, publicURL string, store downloads.Store, opts ...Option) http.Handler {
	return handler(gdb, cliInstall, publicURL, store, &statsCache{now: time.Now}, opts...)
}

func handler(gdb *gorm.DB, cliInstall, publicURL string, store downloads.Store, cache *statsCache, opts ...Option) http.Handler {
	var o options
	for _, f := range opts {
		f(&o)
	}
	script := publicURL + "/install.sh"
	u := urls{Public: publicURL, Admin: publicURL + "/admin"}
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
			Stats: cache.get(r.Context(), gdb),
		}
		if o.ai != nil {
			p.AI = o.ai(r.Context())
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
