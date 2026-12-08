package oauth

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// WorkbenchClientID is the built-in client the relay's tokens are issued to (workbench-relay
// design.md Decision 4). It has no authorization, device or refresh grant: tokens come only from
// POST /api/v1/me/workbench/token, for a signed-in session.
const WorkbenchClientID = "katalog-workbench"

// workbenchClientRowID is the fixed primary key of the client row, which the token endpoint
// creates on first use (no migration). The column requires a redirect URI; this one is never
// matched, because every flow that would read it refuses the client first.
var workbenchClientRowID = uuid.MustParse("0193b000-0000-7000-8000-000000000002")

const workbenchClientRedirect = "urn:katalog:workbench:none"

// WorkbenchToken answers POST /api/v1/me/workbench/token (session only): a fresh access token of
// the user's one workbench grant, scopes katalog and git:write, no resource, no refresh token.
func (s *Server) WorkbenchToken(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	now := time.Now()
	access, hash := newSecret(prefixAccess)
	expires := now.Add(s.Cfg.AccessTTL)
	err := s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO oauth_clients (id, client_id, kind, name, redirect_uris, created_at, updated_at)
			VALUES (?, ?, ?, ?, ARRAY[?], now(), now()) ON CONFLICT (client_id) DO NOTHING`,
			workbenchClientRowID, WorkbenchClientID, KindBuiltin, "Browser workbench", workbenchClientRedirect).Error; err != nil {
			return err
		}
		// One grant per user: two tabs asking at once must not create two.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "workbench-grant:"+u.ID.String()).Error; err != nil {
			return err
		}
		var g Grant
		res := tx.Where("user_id = ? AND client_id = ?", u.ID, workbenchClientRowID).Limit(1).Find(&g)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			g = Grant{UserID: u.ID, ClientID: workbenchClientRowID, Scopes: stringList{ScopeKatalog, ScopeGitWrite}, LastUsedAt: now}
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
		} else if err := tx.Model(&g).Update("last_used_at", now).Error; err != nil {
			return err
		}
		if err := tx.Where("grant_id = ? AND expires_at < ?", g.ID, now).Delete(&Token{}).Error; err != nil {
			return err
		}
		return tx.Create(&Token{GrantID: g.ID, Kind: TokenAccess, TokenHash: hash, ExpiresAt: expires}).Error
	})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"accessToken": access,
		"expiresAt":   expires.UTC(),
		"userId":      u.ID,
		"handle":      u.Handle,
	})
}
