// Package manifest loads and validates a kata manifest: the katalog.yaml (or katalog.yml,
// katalog.json) at the root of a kata repository that names the kata, classifies it, points to
// its instructions and lists its objectives with their checks. Load reads it from any fs.FS (a
// directory or a git tree) and reports every problem with file, line and path.
//
// The same format is published as a JSON Schema for editors and AI tools, served by the api at
// GET /api/v1/schemas/kata-manifest/v1.json.
package manifest

// FileNames are the accepted manifest names, in the order used in messages.
var FileNames = []string{"katalog.yaml", "katalog.yml", "katalog.json"}

type Difficulty string

const (
	Beginner     Difficulty = "beginner"
	Intermediate Difficulty = "intermediate"
	Advanced     Difficulty = "advanced"
)

// Manifest is a kata manifest in format version 1. The json tags are the field names of the
// format; json.Marshal of a loaded Manifest is a valid katalog.json.
type Manifest struct {
	Schema           string       `json:"$schema,omitempty"`
	FormatVersion    int          `json:"formatVersion"`
	Title            string       `json:"title"`
	Summary          string       `json:"summary"`
	Authors          []Author     `json:"authors"`
	License          string       `json:"license"`
	Languages        []string     `json:"languages,omitempty"`
	Tools            []string     `json:"tools,omitempty"`
	Topics           []string     `json:"topics"`
	Difficulty       Difficulty   `json:"difficulty"`
	EstimatedMinutes int          `json:"estimatedMinutes"`
	Prerequisites    []string     `json:"prerequisites,omitempty"`
	Instructions     Instructions `json:"instructions"`
	Objectives       []Objective  `json:"objectives"`
	SuggestedPersona string       `json:"suggestedPersona,omitempty"`

	File string `json:"-"` // which manifest was loaded, e.g. "katalog.yaml"
}

type Author struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

type Instructions struct {
	Learner Instruction  `json:"learner"`
	Teacher *Instruction `json:"teacher,omitempty"`
}

type Instruction struct {
	File    string `json:"file,omitempty"`
	Text    string `json:"text,omitempty"`
	Content string `json:"-"` // resolved Markdown: Text, or the file's content
}

type Objective struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Checks      []string `json:"checks"`
}
