// Package repos holds git repositories: their rows, who may read or write them, and the push policy
// the git binary's hooks ask about. Only the git binary touches the repos on disk.
package repos

import (
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

type Kind string

const (
	KindKata      Kind = "kata"
	KindAttempt   Kind = "attempt"
	KindWorkspace Kind = "workspace"
	KindPersona   Kind = "persona"
	KindAgent     Kind = "agent"
)

type Visibility string

const (
	VisibilitySignedIn Visibility = "signed_in"
	VisibilityPrivate  Visibility = "private"
)

// PlatformOwner is the <owner> path segment of platform-owned repos (OwnerID nil).
const PlatformOwner = "katalog"

// Repository: OwnerID nil means the platform. Stored on disk as <repo root>/<id>.git.
type Repository struct {
	db.Model
	OwnerID    *uuid.UUID `gorm:"type:uuid"`
	Name       string
	Kind       Kind
	Visibility Visibility
	PushedAt   *time.Time
}

func (Repository) TableName() string { return "repositories" }

// nameRe and maxNameLen mirror the CHECK on repositories.name.
var nameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

const maxNameLen = 100

func validName(name string) bool {
	return len(name) <= maxNameLen && nameRe.MatchString(name)
}

// validate checks a new repo against the rules the table's constraints back up; the error message
// goes out with code invalid_repository.
func validate(ownerID *uuid.UUID, name string, kind Kind, vis Visibility) error {
	switch kind {
	case KindKata, KindAttempt, KindWorkspace, KindPersona, KindAgent:
	default:
		return errors.New("kind must be one of kata, attempt, workspace, persona, agent")
	}
	if vis != VisibilitySignedIn && vis != VisibilityPrivate {
		return errors.New("visibility must be signed_in or private")
	}
	if !validName(name) {
		return errors.New("name must be at most 100 lowercase letters, digits and single hyphens between them")
	}
	if kind == KindAgent && ownerID != nil {
		return errors.New("agent repositories can only be owned by the platform")
	}
	if kind == KindWorkspace && vis != VisibilityPrivate {
		return errors.New("workspace repositories must be private")
	}
	return nil
}
