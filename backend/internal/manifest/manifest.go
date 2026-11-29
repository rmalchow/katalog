// Package manifest loads and validates a kata manifest: the katalog.yaml (or katalog.yml,
// katalog.json) at the root of a kata repository that names the kata, classifies it, points to
// its instructions and lists its objectives with their checks. Load reads it from any fs.FS (a
// directory or a git tree) and reports every problem with file, line and path.
//
// The same format is published as a JSON Schema per format version for editors and AI tools, served
// by the api at GET /api/v1/schemas/kata-manifest/v<n>.json. Format version 2 is version 1 plus
// quizzes (quiz.go); answers.go holds the answer files the CLI writes for them.
package manifest

// FileNames are the accepted manifest names, in the order used in messages.
var FileNames = []string{"katalog.yaml", "katalog.yml", "katalog.json"}

type Difficulty string

const (
	Beginner     Difficulty = "beginner"
	Intermediate Difficulty = "intermediate"
	Advanced     Difficulty = "advanced"
)

// Manifest is a kata manifest in format version 1 or 2. The json tags are the field names of the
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
	Quizzes          []Quiz       `json:"quizzes,omitempty"` // format version 2 only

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

// When is the moment a kata quiz is asked; the learner's agent sends it then, nothing on the server
// schedules it.
type When string

const (
	BeforeWork   When = "before_work"   // right after the attempt starts, before any task code
	BeforeSubmit When = "before_submit" // before the attempt's first submission
	AfterPass    When = "after_pass"    // after the attempt passed
)

// Quiz is one entry of quizzes: a questionnaire defined in the kata repository. Body is the quiz
// file, parsed and normalised by Load; it is not part of the manifest's JSON.
type Quiz struct {
	ID   string    `json:"id"`
	File string    `json:"file"`
	When When      `json:"when"`
	Body *QuizBody `json:"-"`
}

// AnswerPath is the answer file the learner's CLI writes for the quiz in an attempt.
func (q Quiz) AnswerPath() string { return AnswerPath(q.ID) }

// AnswerPath is "answers/<quiz id>.yaml".
func AnswerPath(quizID string) string { return "answers/" + quizID + ".yaml" }
