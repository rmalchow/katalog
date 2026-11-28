// Package workspaces is workspaces, personas and agent definitions: platform repositories indexed
// from main, rendering, and generated commits.
package workspaces

import (
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

// Persona is the index row of a persona repository; ID is the repository's id.
type Persona struct {
	db.Model
	Title        string
	Summary      string
	Instructions string
	CommitSHA    string
}

func (Persona) TableName() string { return "personas" }

// AgentFile is one file an agent definition generates; unlike manifest.AgentFile its Content is
// serialised, because the index holds the template text.
type AgentFile struct {
	Path     string `json:"path"`
	Template string `json:"template"`
	Content  string `json:"content"`
}

// Agent is the index row of an agent definition repository; ID is the repository's id.
type Agent struct {
	db.Model
	Title     string
	Summary   string
	SkillsDir string
	Files     []AgentFile `gorm:"serializer:json;type:jsonb"`
	CommitSHA string
}

func (Agent) TableName() string { return "agents" }

// Workspace is the row of a workspace repository; ID is the repository's id. OwnerID duplicates
// repositories.owner_id and never changes.
type Workspace struct {
	db.Model
	OwnerID         uuid.UUID `gorm:"type:uuid"`
	PersonaID       uuid.UUID `gorm:"type:uuid"`
	AgentID         uuid.UUID `gorm:"type:uuid"`
	Objective       string    // the owner's goal, one line; '' means none
	GeneratedCommit *string
	GeneratedPaths  []string `gorm:"serializer:json;type:jsonb"`
	InputsDigest    *string
	GeneratedAt     *time.Time
}

func (Workspace) TableName() string { return "workspaces" }

// PlatformSeed records what the seeder last committed to a shipped platform repository.
type PlatformSeed struct {
	RepositoryID uuid.UUID `gorm:"type:uuid;primaryKey"`
	Digest       string
	CommitSHA    string
	Paths        []string `gorm:"serializer:json;type:jsonb"`
	SeededAt     time.Time
}

func (PlatformSeed) TableName() string { return "platform_seeds" }
