package repos

import "gitlab.rand0m.me/share/katalog/backend/internal/identity"

// CanRead: signed_in repos to any active user; private user repos to the owner; private platform
// repos to admins. Admins get no extra rights on user repos.
func CanRead(u *identity.User, r *Repository) bool {
	if u == nil || u.Status != identity.StatusActive {
		return false
	}
	return r.Visibility == VisibilitySignedIn || CanWrite(u, r)
}

// CanWrite: the owner for user repos, admins for platform repos.
func CanWrite(u *identity.User, r *Repository) bool {
	if u == nil || u.Status != identity.StatusActive {
		return false
	}
	if r.OwnerID == nil {
		return u.Role == identity.RoleAdmin
	}
	return *r.OwnerID == u.ID
}
