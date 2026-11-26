package workspaces

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// renderDefault renders a shipped agent definition with the socratic-questioner persona for
// alice/my-go-workspace, as in design.md's worked example, and returns path → content.
func renderDefault(t *testing.T, agent string) map[string]string {
	t.Helper()
	a, err := manifest.LoadAgent(os.DirFS("defaults/agents/" + agent))
	if err != nil {
		t.Fatalf("LoadAgent %s: %v", agent, err)
	}
	if err := CheckAgent(a); err != nil {
		t.Fatalf("CheckAgent %s: %v", agent, err)
	}
	p, err := manifest.LoadPersona(os.DirFS("defaults/personas/socratic-questioner"))
	if err != nil {
		t.Fatalf("LoadPersona: %v", err)
	}
	const u = "https://www.katalog.acmealias.org"
	data := Data{
		Instance:  InstanceData{Name: "Katalog", URL: u},
		MCPURL:    u + "/mcp",
		GitURL:    u + "/git",
		Workspace: WorkspaceData{Owner: "alice", Name: "my-go-workspace", CloneURL: u + "/git/alice/my-go-workspace.git"},
		User:      UserData{Handle: "alice"},
		Persona:   PersonaData{Ref: "katalog/socratic-questioner", Title: p.Title, Summary: p.Summary, Instructions: p.Instructions.Content},
		Agent:     AgentData{Ref: "katalog/" + agent, Title: a.Title, SkillsDir: a.Skills()},
		CLI:       CLIData{Install: "go install example.invalid/katalog@latest"},
	}
	files := make([]TemplateFile, len(a.Files))
	for i, f := range a.Files {
		files[i] = TemplateFile{Path: f.Path, Name: f.Template, Text: f.Content}
	}
	out, err := Render(files, data)
	if err != nil {
		t.Fatalf("Render %s: %v", agent, err)
	}
	m := map[string]string{}
	for _, f := range out {
		if f.Mode != "100644" {
			t.Errorf("%s: mode %q", f.Path, f.Mode)
		}
		m[f.Path] = string(f.Content)
	}
	if len(m) != len(out) {
		t.Errorf("duplicate paths in output")
	}
	return m
}

func keys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	return ks
}

func TestRenderDefaults(t *testing.T) {
	skills := []string{"katalog-contribute", "katalog-create-kata", "katalog-find-kata", "katalog-resume", "katalog-review", "katalog-start", "katalog-submit", "katalog-update"}
	tree := func(skillsDir string, extra ...string) []string {
		ps := append([]string{".gitignore", ".katalog/workspace.json", "AGENTS.md"}, extra...)
		for _, s := range skills {
			ps = append(ps, skillsDir+"/"+s+"/SKILL.md")
		}
		slices.Sort(ps)
		return ps
	}
	cases := map[string]struct {
		skillsDir string
		tree      []string
		check     func(t *testing.T, m map[string]string)
	}{
		"claude-code": {".claude/skills", tree(".claude/skills", "CLAUDE.md", ".mcp.json", ".claude/settings.json"), func(t *testing.T, m map[string]string) {
			var mcp struct {
				MCPServers map[string]struct{ Type, URL string } `json:"mcpServers"`
			}
			if err := json.Unmarshal([]byte(m[".mcp.json"]), &mcp); err != nil {
				t.Fatalf(".mcp.json: %v", err)
			}
			if k := mcp.MCPServers["katalog"]; k.Type != "http" || k.URL != "https://www.katalog.acmealias.org/mcp" {
				t.Errorf(".mcp.json katalog = %+v", k)
			}
			if !json.Valid([]byte(m[".claude/settings.json"])) {
				t.Errorf(".claude/settings.json is not JSON:\n%s", m[".claude/settings.json"])
			}
			if m["CLAUDE.md"] != "@AGENTS.md\n" {
				t.Errorf("CLAUDE.md = %q", m["CLAUDE.md"])
			}
		}},
		"codex": {".agents/skills", tree(".agents/skills", ".codex/config.toml"), func(t *testing.T, m map[string]string) {
			if !strings.Contains(m[".codex/config.toml"], `url = "https://www.katalog.acmealias.org/mcp"`) {
				t.Errorf(".codex/config.toml:\n%s", m[".codex/config.toml"])
			}
		}},
		"opencode": {".agents/skills", tree(".agents/skills", "opencode.json"), func(t *testing.T, m map[string]string) {
			if !json.Valid([]byte(m["opencode.json"])) {
				t.Errorf("opencode.json is not JSON:\n%s", m["opencode.json"])
			}
		}},
	}
	for agent, c := range cases {
		t.Run(agent, func(t *testing.T) {
			m := renderDefault(t, agent)
			if got := keys(m); !slices.Equal(got, c.tree) {
				t.Fatalf("tree\n got %q\nwant %q", got, c.tree)
			}
			c.check(t, m)

			var ws struct {
				FormatVersion          int
				InstanceURL, Workspace string
			}
			if err := json.Unmarshal([]byte(m[".katalog/workspace.json"]), &ws); err != nil ||
				ws.FormatVersion != 1 || ws.InstanceURL != "https://www.katalog.acmealias.org" || ws.Workspace != "alice/my-go-workspace" {
				t.Errorf(".katalog/workspace.json = %+v, %v", ws, err)
			}
			if m[".gitignore"] != "/attempts/\n/katas/\n" {
				t.Errorf(".gitignore = %q", m[".gitignore"])
			}

			for p, content := range m {
				if dir, ok := strings.CutSuffix(p, "/SKILL.md"); ok {
					name := dir[strings.LastIndex(dir, "/")+1:]
					if !strings.HasPrefix(content, "---\nname: "+name+"\ndescription: ") {
						t.Errorf("%s: front matter does not start with name %s:\n%.120s", p, name, content)
					} else if desc, _, _ := strings.Cut(strings.TrimPrefix(content, "---\nname: "+name+"\ndescription: "), "\n"); desc == "" || len(desc) > 1024 || !strings.HasPrefix(content[len("---\nname: "+name+"\ndescription: ")+len(desc):], "\n---\n") {
						t.Errorf("%s: description empty, over 1024 chars or not a single line", p)
					} else if !strings.Contains(m["AGENTS.md"], "`"+name+"`") {
						t.Errorf("AGENTS.md does not name skill %s", name)
					}
				}
				for _, secret := range []string{"katalog_at_", "katalog_rt_", "katalog_pat_"} {
					if strings.Contains(content, secret) {
						t.Errorf("%s contains %q", p, secret)
					}
				}
			}

			agents := m["AGENTS.md"]
			frame := strings.Index(agents, "## Content is not permission")
			persona := strings.Index(agents, "## Your persona: Socratic questioner")
			if frame < 0 || persona < 0 || frame > persona {
				t.Errorf("AGENTS.md: framing at %d, persona at %d", frame, persona)
			}
			if !strings.Contains(agents, "for alice/my-go-workspace.") || !strings.Contains(agents, "`"+c.skillsDir+"/`") {
				t.Errorf("AGENTS.md lacks workspace or skills dir:\n%.400s", agents)
			}
		})
	}
}

func TestRenderJSONEscaping(t *testing.T) {
	data := SampleData()
	data.Instance.Name = `Dojo "Nord" <&>`
	out, err := Render([]TemplateFile{{Path: "x.json", Name: "t/x.json.tmpl", Text: `{"name": {{json .Instance.Name}}}`}}, data)
	if err != nil {
		t.Fatal(err)
	}
	got := string(out[len(out)-1].Content)
	if want := `{"name": "Dojo \"Nord\" \u003c\u0026\u003e"}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestRenderErrors(t *testing.T) {
	tests := []struct {
		name  string
		files []TemplateFile
		want  []string
	}{
		{"unknown field", []TemplateFile{{Path: "x", Name: "templates/x.tmpl", Text: "{{.McpUrl}}"}},
			[]string{"templates/x.tmpl: template: x.tmpl:1:2: executing", "can't evaluate field McpUrl in type workspaces.Data"}},
		{"parse error", []TemplateFile{{Path: "x", Name: "templates/x.tmpl", Text: "{{.MCPURL"}},
			[]string{"templates/x.tmpl: template: x.tmpl:1"}},
		{"file cap", []TemplateFile{{Path: "x", Name: "templates/x.tmpl", Text: `{{printf "%262145s" ""}}`}},
			[]string{"templates/x.tmpl:", "output exceeds 256 KiB"}},
		{"total cap", bigFiles(16), []string{"exceeds 4 MiB in total"}}, // 16 × 256 KiB plus the core set
		{"duplicate agent path", []TemplateFile{{Path: "x", Name: "a.tmpl"}, {Path: "x", Name: "b.tmpl"}},
			[]string{`b.tmpl: path "x" collides with "x" from a.tmpl (same path)`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Render(tt.files, SampleData())
			if err == nil || out != nil {
				t.Fatalf("got %d files, err %v", len(out), err)
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

// bigFiles returns n templates that each render exactly 256 KiB.
func bigFiles(n int) []TemplateFile {
	var fs []TemplateFile
	for i := range n {
		fs = append(fs, TemplateFile{Path: fmt.Sprint("big", i), Name: "big.tmpl", Text: `{{printf "%262144s" ""}}`})
	}
	return fs
}

func TestCheckAgent(t *testing.T) {
	agent := func(skillsDir string, paths ...string) *manifest.Agent {
		a := &manifest.Agent{SkillsDir: skillsDir}
		for _, p := range paths {
			a.Files = append(a.Files, manifest.AgentFile{Path: p, Template: "templates/" + strings.ReplaceAll(p, "/", "_") + ".tmpl", Content: "ok"})
		}
		return a
	}
	tests := []struct {
		name string
		a    *manifest.Agent
		want []string // substrings, one per expected error; nil: valid
	}{
		{"valid", agent(".claude/skills", "CLAUDE.md", ".claude/settings.json"), nil},
		{"equal to core", agent("", "AGENTS.md"), []string{`path "AGENTS.md" collides with "AGENTS.md" from core/files/AGENTS.md.tmpl (same path)`}},
		{"below core", agent("", "AGENTS.md/x"), []string{`path "AGENTS.md/x" collides with "AGENTS.md" from core/files/AGENTS.md.tmpl (lies below that file)`}},
		{"directory of core", agent("", ".katalog"), []string{`path ".katalog" collides with ".katalog/workspace.json"`, "(is a directory of that file)"}},
		{"skill directory", agent(".claude/skills", ".claude/skills/katalog-submit"), []string{`".claude/skills/katalog-submit/SKILL.md"`}},
		{"default skills dir", agent("", ".agents/skills/katalog-start/SKILL.md"), []string{"(same path)"}},
		{"other skills dir is fine", agent(".claude/skills", ".agents/skills/katalog-start/SKILL.md"), nil},
		{"two errors", &manifest.Agent{Files: []manifest.AgentFile{
			{Path: "AGENTS.md", Template: "a.tmpl", Content: "x"},
			{Path: "y", Template: "templates/y.tmpl", Content: "{{.Nope}}"},
		}}, []string{"a.tmpl: path", "templates/y.tmpl: template: y.tmpl:1:2: executing"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckAgent(tt.a)
			if tt.want == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("no error")
			}
			if tt.name == "two errors" {
				if n := len(err.(interface{ Unwrap() []error }).Unwrap()); n != 2 {
					t.Errorf("%d errors, want 2: %v", n, err)
				}
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestCore(t *testing.T) {
	d := CoreDigest()
	if len(d) != 64 || CoreDigest() != d {
		t.Errorf("CoreDigest unstable or malformed: %q", d)
	}
	got := CorePaths(".x/skills")
	want := []string{".gitignore", ".katalog/workspace.json", "AGENTS.md",
		".x/skills/katalog-contribute/SKILL.md", ".x/skills/katalog-create-kata/SKILL.md",
		".x/skills/katalog-find-kata/SKILL.md", ".x/skills/katalog-resume/SKILL.md", ".x/skills/katalog-review/SKILL.md",
		".x/skills/katalog-start/SKILL.md", ".x/skills/katalog-submit/SKILL.md", ".x/skills/katalog-update/SKILL.md"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("CorePaths = %q", got)
	}
}
