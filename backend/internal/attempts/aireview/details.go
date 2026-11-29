// Package aireview is the pure part of platform reviews (platform-reviews design.md Decision 1):
// it turns the material read from git into the prompt, defines the answer schema and its
// consistency rules, and derives the stored review from a validated answer. It has no database, no
// git client and no AI service, so it can be tested without PostgreSQL.
package aireview

// DetailsVersion is the version of the Details shape.
const DetailsVersion = 1

// Details is stored in reviews.details of a server_ai review and returned by the API as
// review.details (design Decision 12).
type Details struct {
	Version         int               `json:"version"`
	PromptVersion   string            `json:"promptVersion"`
	JobID           string            `json:"jobId"`
	Model           string            `json:"model"`
	Provider        string            `json:"provider"`
	Local           bool              `json:"local"`
	ModelLabel      string            `json:"modelLabel"`
	Confidence      string            `json:"confidence"`
	Escalation      *Escalation       `json:"escalation"` // nil unless the answer replaced a low-confidence one
	Notice          *string           `json:"notice"`
	Objectives      []DetailObjective `json:"objectives"`
	Recommendations []Recommendation  `json:"recommendations"`
	Flags           []Flag            `json:"flags"`
	Input           InputInfo         `json:"input"`
}

// Escalation says that the stored answer was made by the escalation model after a first answer of
// low confidence (review-escalation design.md Decision 7).
type Escalation struct {
	FromModel      string `json:"fromModel"`      // requested model of the first answer
	FromConfidence string `json:"fromConfidence"` // its confidence
	Model          string `json:"model"`          // the escalation model, as configured
}

// DetailObjective is one objective of the version, in manifest order, with all its checks.
type DetailObjective struct {
	ID      string  `json:"id"`
	Met     bool    `json:"met"`
	Comment string  `json:"comment"`
	Checks  []Check `json:"checks"`
}

// Check is one check: Claimed is the model's value, Satisfied the counted one.
type Check struct {
	Index     int        `json:"index"`
	Ref       string     `json:"ref"`  // "clean-cancellation#0"
	Text      string     `json:"text"` // copied from the manifest
	Satisfied bool       `json:"satisfied"`
	Claimed   bool       `json:"claimed"`
	Reasoning string     `json:"reasoning"`
	Evidence  []Evidence `json:"evidence"`
}

// Evidence is one citation; Valid when the path was sent in full and the lines exist in it.
type Evidence struct {
	Path  string `json:"path"`
	Lines string `json:"lines"`
	Valid bool   `json:"valid"`
}

// Recommendation is one hint for the learner.
type Recommendation struct {
	Objective string  `json:"objective"`
	Priority  string  `json:"priority"` // high | medium | low
	Hint      string  `json:"hint"`
	Path      *string `json:"path"`
	Lines     *string `json:"lines"`
}

// Flag sources and kinds.
const (
	SourceModel  = "model"
	SourceServer = "server"

	FlagInjection        = "possible_prompt_injection"
	FlagCannotJudge      = "cannot_judge"
	FlagEvidenceRejected = "evidence_rejected"
	FlagInputTruncated   = "input_truncated"
	FlagInvisibleRemoved = "invisible_text_removed"
)

// Flag is a finding of the model or of the server; clients show unknown kinds by their note.
type Flag struct {
	Kind   string  `json:"kind"`
	Source string  `json:"source"`
	Path   *string `json:"path"`
	Lines  *string `json:"lines"`
	Note   string  `json:"note"`
}

// InputInfo describes what was sent.
type InputInfo struct {
	Digest           string      `json:"digest"` // "sha256:<hex>"
	VersionCommit    string      `json:"versionCommit"`
	SubmissionCommit string      `json:"submissionCommit"`
	Tokens           int         `json:"tokens"`
	MaxTokens        int         `json:"maxTokens"`
	Files            []InputFile `json:"files"`
	Parts            Parts       `json:"parts"`
	Invisible        []Invisible `json:"invisible"`
}

// File statuses and how a file was sent.
const (
	StatusAdded     = "added"
	StatusModified  = "modified"
	StatusDeleted   = "deleted"
	StatusUnchanged = "unchanged"

	SentFull    = "full"
	SentOmitted = "omitted" // left out for the input limit
	SentSkipped = "skipped" // refused by the untrusted-input rules; Reason says why
	SentListed  = "listed"  // a deleted file: named only
)

// Skip reasons besides untrusted.Accept's binary, too_large, vendored and generated.
const (
	SkipSymlink   = "symlink"
	SkipSubmodule = "submodule"
)

// InputFile is one path of either tree.
type InputFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Sent   string `json:"sent"`
	Reason string `json:"reason,omitempty"`
}

// Parts says which optional material was sent.
type Parts struct {
	Diff                bool `json:"diff"`
	Commits             bool `json:"commits"`
	LearnerInstructions bool `json:"learnerInstructions"`
	TeacherInstructions bool `json:"teacherInstructions"`
	PreviousReview      bool `json:"previousReview"`
}

// Invisible is one kind of invisible character removed from one path.
type Invisible struct {
	Path  string `json:"path"`
	Rune  string `json:"rune"` // "U+200B"
	Count int    `json:"count"`
	Lines []int  `json:"lines"`
}
