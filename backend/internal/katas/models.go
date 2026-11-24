// Package katas is the kata catalogue: repositories of kind kata, whose versions are git tags
// (vMAJOR.MINOR.PATCH) indexed from the repo's tags into kata_versions.
package katas

import (
	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// Kata is the catalogue row of a kata repository; ID is the repository's id.
type Kata struct {
	db.Model
	LatestVersionID *uuid.UUID `gorm:"type:uuid"`
}

func (Kata) TableName() string { return "katas" }

// KataVersion is one immutable, indexed version tag of a kata.
type KataVersion struct {
	db.Model
	KataID              uuid.UUID `gorm:"type:uuid"`
	Major, Minor, Patch int
	CommitSHA           string
	Manifest            manifest.Manifest `gorm:"serializer:json;type:jsonb"`
	LearnerInstructions string
	TeacherInstructions *string
	SearchText          string
}

func (KataVersion) TableName() string { return "kata_versions" }

func (v *KataVersion) Semver() Semver { return Semver{v.Major, v.Minor, v.Patch} }

// Loaded returns a copy of the stored manifest with the instruction contents filled in.
func (v *KataVersion) Loaded() *manifest.Manifest {
	m := v.Manifest
	m.Instructions.Learner.Content = v.LearnerInstructions
	if m.Instructions.Teacher != nil {
		t := *m.Instructions.Teacher
		if v.TeacherInstructions != nil {
			t.Content = *v.TeacherInstructions
		}
		m.Instructions.Teacher = &t
	}
	return &m
}
