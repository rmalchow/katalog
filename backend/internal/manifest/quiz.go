package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires/form"
)

const maxQuizzes = 10

// AnswersDir is the folder of a learner's answer files in an attempt; a format version 2 kata may
// not ship it.
const AnswersDir = "answers"

// QuizBody is a quiz file: a questionnaire in the shape of the creation body of
// POST /api/v1/questionnaires, normalised by the questionnaire rules (every default filled in).
// ExpiresIn is the file's text ("24h"), "" when absent.
type QuizBody struct {
	Title     string          `json:"title"`
	Intro     string          `json:"intro,omitempty"`
	ExpiresIn string          `json:"expiresIn,omitempty"`
	Questions []form.Question `json:"questions"`
}

// validateQuizzes checks the quizzes of a format version 2 manifest: unique ids, each file under
// the instruction-file rules and a valid quiz file, and no answers/ in the repository.
func (d *decoder) validateQuizzes(fsys fs.FS, manifestFile string, m *Manifest) {
	bad := d.reported()
	ids := map[string]int{}
	for i := range m.Quizzes {
		q := &m.Quizzes[i]
		p := fmt.Sprintf("quizzes[%d]", i)
		if q.ID != "" && !bad(p+".id") {
			if j, dup := ids[q.ID]; dup {
				d.addAt(p+".id", "duplicate quiz id %q (also quizzes[%d].id)", q.ID, j)
			} else {
				ids[q.ID] = i
			}
		}
		if q.File == "" || bad(p+".file") {
			continue
		}
		content, msg := readInstructionFile(fsys, manifestFile, q.File)
		if msg != "" {
			d.addAt(p+".file", "%s", msg)
			continue
		}
		body, err := ParseQuizFile(q.File, []byte(content))
		if err != nil {
			d.addAt(p+".file", "%s", err.Error())
			continue
		}
		q.Body = body
	}
	if found := answersPath(fsys); found != "" {
		d.add(0, "", "%s: a kata must not contain %s/, the folder belongs to the learner's answer files", found, AnswersDir)
	}
}

// answersPath returns the first path at or below answers/ in fsys, "" when there is none.
func answersPath(fsys fs.FS) string {
	fi, err := fs.Lstat(fsys, AnswersDir)
	if err != nil {
		return ""
	}
	if !fi.IsDir() {
		return AnswersDir
	}
	found := AnswersDir + "/"
	_ = fs.WalkDir(fsys, AnswersDir, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// ParseQuizFile decodes a quiz file strictly (YAML or JSON by its extension; no anchors, no
// duplicate keys), refuses the link fields and quiz, and applies the questionnaire rules. The error
// names name, the line where known and the path inside the file:
// "quizzes/prediction.yaml:14: questions[1].max: a scale has 2 to 11 steps (…)".
func ParseQuizFile(name string, data []byte) (*QuizBody, error) {
	fail := func(line int, p, msg string) error {
		return Error{File: name, Line: line, Path: p, Message: msg}
	}
	root, err := parseByExtension(name, data)
	if e, ok := errors.AsType[Error](err); ok {
		return nil, fail(e.Line, "", e.Message)
	}
	if err != nil {
		return nil, fail(0, "", err.Error())
	}
	if root == nil {
		return nil, fail(0, "", "file is empty")
	}
	v, lines, err := nodeValue(root)
	if e, ok := errors.AsType[Error](err); ok {
		return nil, fail(e.Line, e.Path, e.Message)
	}
	top, ok := v.(map[string]any)
	if !ok {
		return nil, fail(root.Line, "", "must be an object at the top level")
	}
	for _, k := range []string{"attempt", "kata", "quiz"} {
		if _, ok := top[k]; ok {
			return nil, fail(lines.of(k), k, "not allowed in a quiz file (a quiz is linked when it is sent)")
		}
	}
	raw, err := json.Marshal(top)
	if err != nil {
		return nil, fail(0, "", err.Error())
	}
	req, err := form.ParseCreate(raw)
	if errors.Is(err, form.ErrTooLarge) {
		return nil, fail(0, "", "larger than 64 KiB as JSON")
	}
	if fe, ok := errors.AsType[*form.FieldError](err); ok {
		return nil, fail(lines.of(fe.Field), fe.Field, fe.Message)
	}
	if err != nil {
		return nil, fail(0, "", err.Error())
	}
	body := &QuizBody{Title: req.Title, Intro: req.Intro, Questions: req.Questions}
	body.ExpiresIn, _ = top["expiresIn"].(string)
	return body, nil
}

// parseByExtension parses YAML (.yaml, .yml) or JSON (.json) into a node tree; nil is an empty file.
func parseByExtension(name string, data []byte) (*yaml.Node, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	switch strings.ToLower(path.Ext(name)) {
	case ".yaml", ".yml":
		return parseYAML(data)
	case ".json":
		return parseJSON(data)
	}
	return nil, errors.New("must be a .yaml, .yml or .json file")
}

// lineMap maps a path inside a decoded file ("questions[1].options[0].id") to its line.
type lineMap map[string]int

// of returns the line of p or of its nearest recorded parent; 0 when unknown.
func (l lineMap) of(p string) int {
	for {
		if line, ok := l[p]; ok {
			return line
		}
		i := strings.LastIndexAny(p, ".[")
		if i < 0 {
			return l[""]
		}
		p = p[:i]
	}
}

// nodeValue turns a node tree into plain values (map[string]any, []any, string, json.Number, bool,
// nil) as encoding/json would decode them, refusing anchors, aliases and duplicate keys, and records
// the line of every path. Errors are Error values with Line and Path.
func nodeValue(root *yaml.Node) (any, lineMap, error) {
	lines := lineMap{}
	var walk func(n *yaml.Node, p string, line int) (any, error)
	walk = func(n *yaml.Node, p string, line int) (any, error) {
		if _, ok := lines[p]; !ok {
			lines[p] = line
		}
		if n.Kind == yaml.AliasNode || n.Anchor != "" {
			return nil, Error{Line: n.Line, Path: p, Message: "anchors and aliases are not supported"}
		}
		switch n.Kind {
		case yaml.MappingNode:
			m := map[string]any{}
			seen := map[string]int{}
			for i := 0; i+1 < len(n.Content); i += 2 {
				kn, vn := n.Content[i], n.Content[i+1]
				if kn.Kind != yaml.ScalarNode || kn.Anchor != "" || kn.Value == "<<" && kn.ShortTag() == "!!merge" {
					return nil, Error{Line: kn.Line, Path: p, Message: "anchors and aliases are not supported"}
				}
				child := kn.Value
				if p != "" {
					child = p + "." + kn.Value
				}
				if first, dup := seen[kn.Value]; dup {
					return nil, Error{Line: kn.Line, Path: child, Message: fmt.Sprintf("duplicate key (first at line %d)", first)}
				}
				seen[kn.Value] = kn.Line
				v, err := walk(vn, child, kn.Line)
				if err != nil {
					return nil, err
				}
				m[kn.Value] = v
			}
			return m, nil
		case yaml.SequenceNode:
			s := make([]any, 0, len(n.Content))
			for i, c := range n.Content {
				v, err := walk(c, fmt.Sprintf("%s[%d]", p, i), c.Line)
				if err != nil {
					return nil, err
				}
				s = append(s, v)
			}
			return s, nil
		case yaml.ScalarNode:
			switch n.ShortTag() {
			case "!!null":
				return nil, nil
			case "!!bool":
				b, err := strconv.ParseBool(n.Value)
				if err != nil {
					return strings.EqualFold(n.Value, "true"), nil
				}
				return b, nil
			case "!!int":
				i, err := strconv.ParseInt(strings.ReplaceAll(n.Value, "_", ""), 0, 64)
				if err != nil {
					return nil, Error{Line: n.Line, Path: p, Message: "number out of range"}
				}
				return json.Number(strconv.FormatInt(i, 10)), nil
			case "!!float":
				f, err := strconv.ParseFloat(n.Value, 64)
				if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
					return nil, Error{Line: n.Line, Path: p, Message: "not a finite number"}
				}
				return json.Number(strconv.FormatFloat(f, 'g', -1, 64)), nil
			default: // !!str, and timestamps or binary read as their text
				return n.Value, nil
			}
		}
		return nil, Error{Line: n.Line, Path: p, Message: "unsupported YAML node"}
	}
	v, err := walk(root, "", root.Line)
	return v, lines, err
}
