package workspaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"
	"text/template"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Data is everything a template can use. It holds no secret by construction.
type Data struct {
	Instance  InstanceData
	MCPURL    string // Instance.URL + "/mcp"
	GitURL    string // Instance.URL + "/git"
	Workspace WorkspaceData
	User      UserData
	Persona   PersonaData
	Agent     AgentData
	CLI       CLIData
}

type (
	InstanceData  struct{ Name, URL string }                         // "Katalog", "https://www.katalog.acmealias.org"
	WorkspaceData struct{ Owner, Name, CloneURL, Objective string }  // "alice", "my-go-workspace", ".../git/alice/my-go-workspace.git", "I want to learn Go" or ""
	UserData      struct{ Handle string }                            // "alice"
	PersonaData   struct{ Ref, Title, Summary, Instructions string } // "katalog/socratic-questioner", …
	AgentData     struct{ Ref, Title, SkillsDir string }             // "katalog/claude-code", "Claude Code", ".claude/skills"
	CLIData       struct{ Install string }                           // KATALOG_CLI_INSTALL
)

// TemplateFile is one template: output path, a name for error messages, and the template text.
type TemplateFile struct {
	Path, Name, Text string
}

const (
	maxFileOutput  = 256 << 10
	maxTotalOutput = 4 << 20
)

// SampleData fills every field with a non-empty placeholder, for the push rule's trial render.
func SampleData() Data {
	const u = "https://katalog.example.invalid"
	return Data{
		Instance:  InstanceData{Name: "Sample Katalog", URL: u},
		MCPURL:    u + "/mcp",
		GitURL:    u + "/git",
		Workspace: WorkspaceData{Owner: "sample-user", Name: "sample-workspace", CloneURL: u + "/git/sample-user/sample-workspace.git", Objective: "Sample objective."},
		User:      UserData{Handle: "sample-user"},
		Persona:   PersonaData{Ref: "katalog/sample-persona", Title: "Sample persona", Summary: "A sample persona.", Instructions: "Sample instructions."},
		Agent:     AgentData{Ref: "katalog/sample-agent", Title: "Sample agent", SkillsDir: manifest.DefaultSkillsDir},
		CLI:       CLIData{Install: "sample install command"},
	}
}

// jsonString is the template helper "json": {{json .MCPURL}} → "https://…/mcp", quoted and escaped.
// The literal is also a valid TOML basic string.
func jsonString(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// cappedBuffer fails a write that would grow it beyond max bytes.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		return 0, fmt.Errorf("output exceeds %d KiB", b.max>>10)
	}
	return b.Buffer.Write(p)
}

// Render renders the core template set (skills under data.Agent.SkillsDir) followed by agentFiles,
// mode 100644 each. It reports every error it finds (duplicate or colliding output paths, parse and
// execution errors, size caps) joined with errors.Join.
//
// ponytail: a field used only inside an {{if}} branch the data does not take escapes the trial
// render in CheckAgent; upgrade path: walk template.Tree and check every FieldNode against Data.
// ponytail: templates run without a time limit (admin-written, output capped, nothing big to range
// over, but {{range 1000000000}}{{end}} would still burn CPU); upgrade path: reject range over
// integers in the same parse-tree walk.
func Render(agentFiles []TemplateFile, data Data) ([]repos.File, error) {
	all := append(coreFiles(data.Agent.SkillsDir), agentFiles...)
	var errs []error
	ok := make([]bool, len(all))
	for i, f := range all {
		ok[i] = true
		// ponytail: O(n²) over the core set plus at most 50 agent files.
		for _, g := range all[:i] {
			var how string
			switch {
			case g.Path == f.Path:
				how = "same path"
			case strings.HasPrefix(f.Path, g.Path+"/"):
				how = "lies below that file"
			case strings.HasPrefix(g.Path, f.Path+"/"):
				how = "is a directory of that file"
			default:
				continue
			}
			errs = append(errs, fmt.Errorf("%s: path %q collides with %q from %s (%s)", f.Name, f.Path, g.Path, g.Name, how))
			ok[i] = false
			break
		}
	}

	out := make([]repos.File, 0, len(all))
	total := 0
	for i, f := range all {
		if !ok[i] {
			continue
		}
		t, err := template.New(path.Base(f.Name)).Option("missingkey=error").
			Funcs(template.FuncMap{"json": jsonString}).Parse(f.Text)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.Name, err))
			continue
		}
		buf := &cappedBuffer{max: maxFileOutput}
		if err := t.Execute(buf, data); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.Name, err))
			continue
		}
		if total += buf.Len(); total > maxTotalOutput {
			errs = append(errs, fmt.Errorf("rendered output exceeds %d MiB in total", maxTotalOutput>>20))
			break
		}
		out = append(out, repos.File{Path: f.Path, Content: buf.Bytes(), Mode: "100644"})
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

// CheckAgent checks what manifest.LoadAgent cannot: no output path collides with the core set for
// the definition's skills directory, and every template parses and executes against SampleData.
// The result joins one error per problem (errors.Join); nil when the definition is usable.
func CheckAgent(a *manifest.Agent) error {
	files := make([]TemplateFile, len(a.Files))
	for i, f := range a.Files {
		files[i] = TemplateFile{Path: f.Path, Name: f.Template, Text: f.Content}
	}
	data := SampleData()
	data.Agent.SkillsDir = a.Skills()
	_, err := Render(files, data)
	return err
}
