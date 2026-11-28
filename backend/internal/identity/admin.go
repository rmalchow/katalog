package identity

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
)

const inviteTTL = 7 * 24 * time.Hour

type adminItem struct {
	ID            uuid.UUID `json:"id"`
	Handle        string    `json:"handle"`
	Email         *string   `json:"email"`
	EmailVerified bool      `json:"emailVerified"`
	DisplayName   string    `json:"displayName"`
	Role          Role      `json:"role"`
	Status        Status    `json:"status"`
	Providers     []string  `json:"providers"`
	HasPassword   bool      `json:"hasPassword"`
	CreatedAt     time.Time `json:"createdAt"`
	// LastSeenAt: the latest use of a live session, OAuth grant or access token, to within an hour
	// for sessions (refreshAfter) and a day for tokens; null when none (admin-path design.md Decision 5).
	LastSeenAt *time.Time `json:"lastSeenAt"`
	Katas      int        `json:"katas"`    // katas the user owns, drafts included
	Attempts   int        `json:"attempts"` // the user's attempts
}

// userStats are the per-user numbers of the admin list, read in one grouped query per page.
type userStats struct {
	UserID     uuid.UUID
	LastSeenAt *time.Time
	Katas      int
	Attempts   int
}

func (s *Service) adminItems(r *http.Request, users []User) ([]adminItem, error) {
	ids := make([]uuid.UUID, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	var idents []OIDCIdentity
	if len(ids) > 0 {
		if err := s.DB.WithContext(r.Context()).Where("user_id IN ?", ids).Order("provider").Find(&idents).Error; err != nil {
			return nil, err
		}
	}
	prov := map[uuid.UUID][]string{}
	for _, i := range idents {
		prov[i.UserID] = append(prov[i.UserID], i.Provider)
	}
	stats := map[uuid.UUID]userStats{}
	if len(ids) > 0 {
		// One grouped scan per page (at most 100 ids); sessions, grants, tokens and repositories are
		// indexed by user/owner.
		var rows []userStats
		err := s.DB.WithContext(r.Context()).Raw(`
SELECT u.id AS user_id,
       GREATEST(
         (SELECT max(updated_at) FROM sessions WHERE user_id = u.id AND expires_at > now()),
         (SELECT max(last_used_at) FROM oauth_grants WHERE user_id = u.id),
         (SELECT max(last_used_at) FROM personal_access_tokens WHERE user_id = u.id)
       ) AS last_seen_at,
       (SELECT count(*) FROM katas k JOIN repositories r ON r.id = k.id WHERE r.owner_id = u.id) AS katas,
       (SELECT count(*) FROM attempts a JOIN repositories r ON r.id = a.id WHERE r.owner_id = u.id) AS attempts
FROM users u WHERE u.id IN ?`, ids).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		for _, st := range rows {
			stats[st.UserID] = st
		}
	}
	items := make([]adminItem, 0, len(users))
	for _, u := range users {
		p := prov[u.ID]
		if p == nil {
			p = []string{}
		}
		st := stats[u.ID]
		items = append(items, adminItem{u.ID, u.Handle, u.Email, u.EmailVerifiedAt != nil, u.DisplayName,
			u.Role, u.Status, p, u.PasswordHash != nil, u.CreatedAt, st.LastSeenAt, st.Katas, st.Attempts})
	}
	return items, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ListUsers: GET /api/v1/admin/users?q=&status=&role=&after=|offset=&limit=; with offset also total and nextOffset.
func (s *Service) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := s.DB.WithContext(r.Context())
	if term := r.URL.Query().Get("q"); term != "" {
		if utf8.RuneCountInString(term) > 100 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "q must be at most 100 characters")
			return
		}
		// ponytail: unindexed ILIKE scan over users; fine to tens of thousands. Upgrade: pg_trgm GIN index on the three columns.
		pat := "%" + likeEscaper.Replace(term) + "%"
		q = q.Where(`handle ILIKE ? ESCAPE '\' OR email ILIKE ? ESCAPE '\' OR display_name ILIKE ? ESCAPE '\'`, pat, pat, pat)
	}
	if st := r.URL.Query().Get("status"); st != "" {
		if Status(st) != StatusPending && Status(st) != StatusActive && Status(st) != StatusDisabled {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "status must be pending, active or disabled")
			return
		}
		q = q.Where("status = ?", st)
	}
	if ro := r.URL.Query().Get("role"); ro != "" {
		if Role(ro) != RoleUser && Role(ro) != RoleAdmin {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "role must be user or admin")
			return
		}
		q = q.Where("role = ?", ro)
	}
	offset := -1 // no offset: cursor paging, no total
	if o := r.URL.Query().Get("offset"); o != "" {
		n, err := strconv.Atoi(o)
		if err != nil || n < 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "offset must be 0 or more")
			return
		}
		offset = n
	}
	if a := r.URL.Query().Get("after"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "after must be a user id")
			return
		}
		if offset >= 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "after and offset exclude each other")
			return
		}
		q = q.Where("id > ?", id)
	}
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be 1 to 100")
			return
		}
		limit = n
	}
	page := map[string]any{}
	if offset >= 0 {
		var total int64
		if err := q.Session(&gorm.Session{}).Model(&User{}).Count(&total).Error; err != nil {
			httpx.Internal(w, err)
			return
		}
		var next *int
		if offset+limit < int(total) {
			next = new(offset + limit)
		}
		page["total"], page["nextOffset"] = total, next
		q = q.Offset(offset)
	}
	var users []User
	if err := q.Order("id").Limit(limit).Find(&users).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	items, err := s.adminItems(r, users)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	page["users"] = items
	httpx.WriteJSON(w, http.StatusOK, page)
}

// GetUser: GET /api/v1/admin/users/{id}.
func (s *Service) GetUser(w http.ResponseWriter, r *http.Request) {
	id, ok := adminTarget(w, r)
	if !ok {
		return
	}
	var u User
	err := s.DB.WithContext(r.Context()).First(&u, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		httpx.NotFound(w, r)
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	items, err := s.adminItems(r, []User{u})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items[0])
}

// InviteUser: POST /api/v1/admin/users.
func (s *Service) InviteUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Handle string `json:"handle"`
		Email  string `json:"email"`
		Role   Role   `json:"role"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	st, err := s.settings(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if !st.PasswordAuth {
		httpx.Error(w, http.StatusConflict, "password_auth_disabled", "password sign-in is disabled")
		return
	}
	handle := NormalizeHandle(req.Handle)
	if err := ValidHandle(handle); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_handle", err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if at := strings.Index(email, "@"); at < 1 || at == len(email)-1 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "email is not valid")
		return
	}
	if req.Role == "" {
		req.Role = RoleUser
	}
	if req.Role != RoleUser && req.Role != RoleAdmin {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "role must be user or admin")
		return
	}
	u := &User{Handle: handle, Email: &email, Role: req.Role, Status: StatusActive}
	var token string
	err = s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(u).Error; err != nil {
			return err
		}
		if err := notifyAdmins(r.Context(), tx, u.ID); err != nil {
			return err
		}
		var err error
		token, _, err = issueToken(r.Context(), tx, u, PurposeResetPassword, inviteTTL)
		return err
	})
	if c, ok := db.UniqueViolation(err); ok {
		code := "email_taken"
		if c == "users_handle_key" {
			code = "handle_taken"
		}
		httpx.Error(w, http.StatusConflict, code, strings.Replace(code, "_", " ", 1))
		return
	}
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := s.Mail.Send(r.Context(), mail.Invite(email, st.Name, s.link("/reset-password", token))); err != nil {
		slog.Error("send invite", "err", err) // the user exists; an admin can use "forgot password" on their behalf
	}
	items, err := s.adminItems(r, []User{*u})
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, items[0])
}

// adminTarget parses {id}; malformed answers 404.
func adminTarget(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return id, false
	}
	return id, true
}

var errLastAdmin = errors.New("last admin")

// PatchUser: PATCH /api/v1/admin/users/{id}.
func (s *Service) PatchUser(w http.ResponseWriter, r *http.Request) {
	id, ok := adminTarget(w, r)
	if !ok {
		return
	}
	var req struct {
		Role   *Role   `json:"role"`
		Status *Status `json:"status"`
	}
	if err := httpx.ReadJSON(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.Role != nil && *req.Role != RoleUser && *req.Role != RoleAdmin {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "role must be user or admin")
		return
	}
	if req.Status != nil && *req.Status != StatusActive && *req.Status != StatusDisabled {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "status must be active or disabled")
		return
	}
	var u User
	err := s.DB.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Lock every active admin so concurrent demotions cannot each see "another admin remains".
		var admins []User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("role = ? AND status = ?", RoleAdmin, StatusActive).Find(&admins).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", id).Error; err != nil {
			return err
		}
		upd := map[string]any{}
		if req.Role != nil {
			upd["role"] = *req.Role
		}
		if req.Status != nil {
			if u.Status == StatusPending {
				return errNotPending // reused as "must be approved first"
			}
			upd["status"] = *req.Status
		}
		role, status := u.Role, u.Status
		if v, ok := upd["role"]; ok {
			role = v.(Role)
		}
		if v, ok := upd["status"]; ok {
			status = v.(Status)
		}
		if u.Role == RoleAdmin && u.Status == StatusActive && !(role == RoleAdmin && status == StatusActive) && len(admins) == 1 {
			return errLastAdmin
		}
		if len(upd) == 0 {
			return nil
		}
		if err := tx.Model(&u).Updates(upd).Error; err != nil {
			return err
		}
		if err := notifyAdmins(r.Context(), tx, u.ID); err != nil {
			return err
		}
		if status == StatusDisabled {
			if err := tx.Where("user_id = ?", u.ID).Delete(&Session{}).Error; err != nil {
				return err
			}
			return notifySessionsEnded(r.Context(), tx, u.ID)
		}
		return nil
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.NotFound(w, r)
	case errors.Is(err, errLastAdmin):
		httpx.Error(w, http.StatusConflict, "last_admin", "the instance needs at least one active admin")
	case errors.Is(err, errNotPending):
		httpx.Error(w, http.StatusConflict, "pending", "approve a pending user instead")
	case err != nil:
		httpx.Internal(w, err)
	default:
		items, err := s.adminItems(r, []User{u})
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, items[0])
	}
}

var errNotPending = errors.New("not pending")

// pendingUser loads {id} and answers 404 or 409 not_pending itself.
func (s *Service) pendingUser(w http.ResponseWriter, r *http.Request) (*User, bool) {
	id, ok := adminTarget(w, r)
	if !ok {
		return nil, false
	}
	var u User
	err := s.DB.WithContext(r.Context()).First(&u, "id = ?", id).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		httpx.NotFound(w, r)
	case err != nil:
		httpx.Internal(w, err)
	case u.Status != StatusPending:
		httpx.Error(w, http.StatusConflict, "not_pending", "user is not pending")
	default:
		return &u, true
	}
	return nil, false
}

// notifyAdminsLogged is notifyAdmins after a write that is already done: a failure is logged only.
func (s *Service) notifyAdminsLogged(ctx context.Context, user uuid.UUID) {
	if err := notifyAdmins(ctx, s.DB, user); err != nil {
		slog.ErrorContext(ctx, "publish admin.users.changed", "err", err)
	}
}

// ApproveUser: POST /api/v1/admin/users/{id}/approve.
func (s *Service) ApproveUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.pendingUser(w, r)
	if !ok {
		return
	}
	res := s.DB.WithContext(r.Context()).Model(&User{}).Where("id = ? AND status = ?", u.ID, StatusPending).Update("status", StatusActive)
	if res.Error != nil {
		httpx.Internal(w, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		httpx.Error(w, http.StatusConflict, "not_pending", "user is not pending")
		return
	}
	s.notifyAdminsLogged(r.Context(), u.ID)
	if u.Email != nil {
		st, err := s.settings(r.Context())
		if err == nil {
			err = s.Mail.Send(r.Context(), mail.Approved(*u.Email, st.Name, s.Cfg.PublicURL+"/signin"))
		}
		if err != nil {
			slog.Error("send approval", "err", err)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// RejectUser: POST /api/v1/admin/users/{id}/reject.
func (s *Service) RejectUser(w http.ResponseWriter, r *http.Request) {
	u, ok := s.pendingUser(w, r)
	if !ok {
		return
	}
	res := s.DB.WithContext(r.Context()).Where("id = ? AND status = ?", u.ID, StatusPending).Delete(&User{})
	if res.Error != nil {
		httpx.Internal(w, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		httpx.Error(w, http.StatusConflict, "not_pending", "user is not pending")
		return
	}
	s.notifyAdminsLogged(r.Context(), u.ID)
	w.WriteHeader(http.StatusNoContent)
}
