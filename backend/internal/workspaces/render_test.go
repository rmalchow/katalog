package workspaces

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		Workspace: WorkspaceData{Owner: "alice", Name: "my-go-workspace", CloneURL: u + "/git/alice/my-go-workspace.git", Objective: "I want to learn Go"},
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
	t.Parallel()
	skills := []string{"katalog-ask", "katalog-contribute", "katalog-create-kata", "katalog-find-kata", "katalog-resume", "katalog-review", "katalog-start", "katalog-submit", "katalog-update"}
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
			if k := mcp.MCPServers["katalog"]; k.Type != "http" || k.URL != "${KATALOG_MCP_URL:-https://www.katalog.acmealias.org/mcp}" {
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
				FormatVersion                     int
				InstanceURL, Workspace, Objective string
			}
			if err := json.Unmarshal([]byte(m[".katalog/workspace.json"]), &ws); err != nil ||
				ws.FormatVersion != 1 || ws.InstanceURL != "https://www.katalog.acmealias.org" || ws.Workspace != "alice/my-go-workspace" ||
				ws.Objective != "I want to learn Go" {
				t.Errorf(".katalog/workspace.json = %+v, %v", ws, err)
			}
			if m[".gitignore"] != "/attempts\n/katas\n/.katalog/local/\n" {
				t.Errorf(".gitignore = %q", m[".gitignore"])
			}
			for _, w := range []string{"links to the learner's shared folders", "kata reference", "`katalog status` in the attempt\n  names its path", "Never edit, commit or push there"} {
				if !strings.Contains(m["AGENTS.md"], w) {
					t.Errorf("AGENTS.md lacks %q", w)
				}
			}

			for p, content := range m {
				if strings.HasSuffix(p, "katalog-create-kata/SKILL.md") {
					for _, w := range []string{"katalog kata rename", "katalog kata delete <owner>/<name> --yes", "explicit yes"} {
						if !strings.Contains(content, w) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
				}
				// Kata check guidance (kata-checks): the check comes before the step that asks to publish.
				for flow, publish := range map[string]string{"katalog-create-kata": "## Publish", "katalog-contribute": "git tag v1.1.0"} {
					if !strings.HasSuffix(p, flow+"/SKILL.md") {
						continue
					}
					check, pub := strings.Index(content, "`katalog kata check`"), strings.Index(content, publish)
					if check < 0 || pub < 0 || check > pub {
						t.Errorf("%s: katalog kata check at %d, publish step %q at %d", p, check, publish, pub)
					}
					for _, w := range []string{"katalog kata checks --version", "--wait", "recommendation", "AI provider", "FLAG", "held", "admin can", "published only once its check passes"} {
						if !strings.Contains(strings.Join(strings.Fields(content), " "), w) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
					if flow == "katalog-contribute" && (!strings.Contains(content, "get_kata_checks") || !strings.Contains(content, "propose fixes for the next version")) {
						t.Errorf("%s does not read the recommendations to propose fixes", p)
					}
				}
				if strings.HasSuffix(p, "katalog-ask/SKILL.md") {
					for _, w := range []string{"katalog questionnaire create", "create_questionnaire", "wait_for_questionnaire", "answers.md", "on the attempt's page", "on the workspace's page"} {
						if !strings.Contains(content, w) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
				}
				// follow-agent: the flows that show pages name both ways to show one.
				for _, flow := range []string{"katalog-start", "katalog-resume", "katalog-review", "katalog-ask"} {
					if strings.HasSuffix(p, flow+"/SKILL.md") && (!strings.Contains(content, "katalog open") || !strings.Contains(content, "show_in_browser")) {
						t.Errorf("%s does not name katalog open and show_in_browser", p)
					}
				}
				// Editor guidance (editor-opens-work).
				for _, flow := range []string{"katalog-start", "katalog-resume", "katalog-create-kata"} {
					if !strings.HasSuffix(p, flow+"/SKILL.md") {
						continue
					}
					for _, w := range []string{"editorOpened", "Open it yourself with:", "Never open an editor yourself"} {
						if !strings.Contains(strings.Join(strings.Fields(content), " "), w) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
				}
				if strings.HasSuffix(p, "katalog-ask/SKILL.md") && !strings.Contains(content, "Follow your agent") {
					t.Errorf("%s does not say how the learner turns following on", p)
				}
				for _, flow := range []string{"katalog-start", "katalog-resume", "katalog-find-kata", "katalog-review", "katalog-create-kata"} {
					if strings.HasSuffix(p, flow+"/SKILL.md") && !strings.Contains(content, "katalog-ask") {
						t.Errorf("%s does not route to katalog-ask", p)
					}
				}
				if strings.HasSuffix(p, "katalog-start/SKILL.md") && !strings.Contains(strings.Join(strings.Fields(content), " "), "ask the learner to fill in a file") {
					t.Errorf("%s does not forbid asking the learner to fill in a file", p)
				}
				if strings.HasSuffix(p, "katalog-review/SKILL.md") {
					for _, w := range []string{"katalog review request", "request_human_review", "explicit yes"} {
						if !strings.Contains(content, w) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
				}
				// Platform review guidance (review-delivery).
				for _, flow := range []string{"katalog-review", "katalog-submit"} {
					if strings.HasSuffix(p, flow+"/SKILL.md") {
						for _, w := range []string{"katalog review request --ai", "request_ai_review", "wait_for_review", ".katalog/reviews/", "katalog review wait", "disclosure line"} {
							if !strings.Contains(content, w) {
								t.Errorf("%s lacks %q", p, w)
							}
						}
					}
				}
				if strings.HasSuffix(p, "katalog-review/SKILL.md") {
					flat := strings.Join(strings.Fields(content), " ")
					for _, w := range []string{"Never write the fix", "one recommendation", "katalog review show",
						"confidence` is `low`, say that the reviewer was unsure and suggest a human review",
						"when a platform review's confidence is `low`", "only when platform reviews are off"} {
						if !strings.Contains(strings.ToLower(flat), strings.ToLower(w)) {
							t.Errorf("%s lacks %q", p, w)
						}
					}
				}
				if strings.HasSuffix(p, "katalog-resume/SKILL.md") && !strings.Contains(content, ".katalog/reviews/") {
					t.Errorf("%s does not name .katalog/reviews/", p)
				}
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
			// Platform reviews named in the content framing, before the persona.
			if frame >= 0 && persona > frame && !strings.Contains(strings.ToLower(agents[frame:persona]), "platform reviews") {
				t.Errorf("AGENTS.md: content framing does not name platform reviews")
			}
			if !strings.Contains(agents, "for alice/my-go-workspace.") || !strings.Contains(agents, "`"+c.skillsDir+"/`") {
				t.Errorf("AGENTS.md lacks workspace or skills dir:\n%.400s", agents)
			}
		})
	}
}

// TestQuestionnaireGuidance: the scenarios of "Questionnaire guidance" (questionnaires-in-git
// specs/workspaces): kata quizzes through answers/<quiz>.yaml, ad-hoc questionnaires in journal/,
// quiz timing in the flows, authoring quizzes, and the two folders in AGENTS.md.
func TestQuestionnaireGuidance(t *testing.T) {
	t.Parallel()
	m := renderDefault(t, "claude-code")
	flat := func(p string) string {
		t.Helper()
		c, ok := m[p]
		if !ok {
			t.Fatalf("%s not rendered", p)
		}
		return strings.Join(strings.Fields(c), " ")
	}
	skill := func(name string) string { return flat(".claude/skills/" + name + "/SKILL.md") }
	has := func(where, text string, wants ...string) {
		t.Helper()
		for _, w := range wants {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q", where, w)
			}
		}
	}
	before := func(where, text, first, second string) {
		t.Helper()
		i, j := strings.Index(text, first), strings.Index(text, second)
		if i < 0 || j < 0 || i > j {
			t.Errorf("%s: %q (at %d) does not come before %q (at %d)", where, first, i, second, j)
		}
	}

	// Skill rendered.
	ask := skill("katalog-ask")
	if !strings.HasPrefix(m[".claude/skills/katalog-ask/SKILL.md"], "---\nname: katalog-ask\n") {
		t.Error("katalog-ask: front matter lacks name: katalog-ask")
	}
	has("katalog-ask", ask, "katalog questionnaire create", "create_questionnaire", "wait_for_questionnaire")

	// Quiz guidance in katalog-ask.
	has("katalog-ask", ask,
		"katalog questionnaire create --from answers/<quiz>.yaml", "katalog questionnaire wait --from answers/<quiz>.yaml",
		"katalog questionnaire get <id> --write answers/<quiz>.yaml", "`quiz`", "before any further work",
		"Answer quiz <quiz>", "git commit --only -- answers/<quiz>.yaml",
		"formatVersion: 1", "questionnaire:", "submittedAt:", "answer:",
		"--journal", "--topic", "journal/", "not_in_workspace", "Never in an attempt",
		"Never copy answers into other files", "katalog status", "Editor fallback", "ANSWERS.md",
		"Accept a decline", "Never ask for passwords, tokens", "never ask them to type answers into a file")
	if strings.Contains(ask, "Never copy questionnaire answers into files or commits") {
		t.Error("katalog-ask still forbids writing answers into any file or commit")
	}

	// Flows route to the skill; start and resume send before_work quizzes before task code.
	for _, flow := range []string{"katalog-start", "katalog-resume", "katalog-find-kata", "katalog-review", "katalog-submit"} {
		has(flow, skill(flow), "katalog-ask")
	}
	start, resume := skill("katalog-start"), skill("katalog-resume")
	has("katalog-start", start, "ask the learner to fill in a file", "before_work", "Add quiz answer files",
		"only after its answers are committed", "--from answers/<quiz>.yaml", "--journal")
	before("katalog-start", start, "before_work", "Agree with the learner on a small first step")
	has("katalog-resume", resume, "before_work", "only after its answers are committed", "--from answers/<quiz>.yaml",
		"answers/*.yaml")
	before("katalog-resume", resume, "before_work", "agree with the learner on what to work on next")

	// Journal read by the flows that pitch a kata or its hints.
	for _, flow := range []string{"katalog-find-kata", "katalog-start", "katalog-resume"} {
		has(flow, skill(flow), "journal/")
	}

	// Submit: before_submit before submitting, warnings read, after_pass after a pass.
	submit := skill("katalog-submit")
	has("katalog-submit", submit, "before_submit", "after_pass", "quiz warnings", "submits anyway")
	before("katalog-submit", submit, "before_submit", "`katalog submit`. It submits")
	has("katalog-review", skill("katalog-review"), "after_pass")

	// Authoring guidance.
	has("katalog-create-kata", skill("katalog-create-kata"), "quizzes:", "formatVersion: 2", "answers/",
		"`answers/prediction.yaml`", "TEACHER.md", "Never ship an `answers/` folder", "kata-manifest/v2.json",
		"katalog questionnaire create quizzes/prediction.yaml", "before_work", "before_submit", "after_pass",
		"never ask learners to fill in a file such as `ANSWERS.md` by hand", "katalog-ask")

	// Folders explained; the workspace is pushed after a rebase.
	agents := flat("AGENTS.md")
	has("AGENTS.md", agents, "`answers/` in an attempt", "every signed-in user", "`journal/` in this workspace",
		"private to this workspace", "git pull --rebase", "git push",
		"katalog questionnaire create --from answers/<quiz>.yaml", "--journal")
	has("katalog-update", skill("katalog-update"), "git pull --rebase", "git push", "journal/", "end of a session")
}

func TestRenderJSONEscaping(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	d := CoreDigest()
	if len(d) != 64 || CoreDigest() != d {
		t.Errorf("CoreDigest unstable or malformed: %q", d)
	}
	got := CorePaths(".x/skills")
	want := []string{".gitignore", ".katalog/workspace.json", "AGENTS.md", ".x/skills/katalog-ask/SKILL.md",
		".x/skills/katalog-contribute/SKILL.md", ".x/skills/katalog-create-kata/SKILL.md",
		".x/skills/katalog-find-kata/SKILL.md", ".x/skills/katalog-resume/SKILL.md", ".x/skills/katalog-review/SKILL.md",
		".x/skills/katalog-start/SKILL.md", ".x/skills/katalog-submit/SKILL.md", ".x/skills/katalog-update/SKILL.md"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("CorePaths = %q", got)
	}
}

// TestObjectiveTemplates: the objective reaches workspace.json (always present, "" when none) and the
// skills that read it say so (workspace-objective-delete design.md Decision 2).
func TestObjectiveTemplates(t *testing.T) {
	t.Parallel()
	data := SampleData()
	for _, objective := range []string{"", `Learn "Go" & <Rust>`} {
		data.Workspace.Objective = objective
		out, err := Render(nil, data)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, f := range out {
			m[f.Path] = string(f.Content)
		}
		var ws map[string]any
		if err := json.Unmarshal([]byte(m[".katalog/workspace.json"]), &ws); err != nil {
			t.Fatalf("%q: %v", objective, err)
		}
		if got, ok := ws["objective"]; !ok || got != objective {
			t.Errorf("%q: workspace.json objective = %v (present %v)", objective, got, ok)
		}
		for _, skill := range []string{"katalog-find-kata", "katalog-start", "katalog-resume", "katalog-review", "katalog-create-kata"} {
			p := data.Agent.SkillsDir + "/" + skill + "/SKILL.md"
			if !strings.Contains(m[p], "`objective`") || !strings.Contains(m[p], ".katalog/workspace.json") {
				t.Errorf("%s does not point to the objective in .katalog/workspace.json", p)
			}
		}
	}
}

// TestCLIUpdateGuidance: AGENTS.md and the update skill name katalog update, and the skill treats a
// refused update as a stop (cli-self-update design.md Decision 20).
func TestCLIUpdateGuidance(t *testing.T) {
	t.Parallel()
	data := SampleData()
	out, err := Render(nil, data)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, f := range out {
		m[f.Path] = string(f.Content)
	}
	skill := m[data.Agent.SkillsDir+"/katalog-update/SKILL.md"]
	for _, w := range []string{"katalog update --check", "katalog update", "signature_invalid", "never work around", "do not run the install script"} {
		if !strings.Contains(strings.ToLower(skill), strings.ToLower(w)) {
			t.Errorf("katalog-update skill lacks %q", w)
		}
	}
	if !strings.Contains(m["AGENTS.md"], "katalog update") {
		t.Error("AGENTS.md does not name katalog update")
	}
}

// TestObjectiveInDigest: changing only the objective changes the inputs digest, so the workspace
// reads as outdated.
func TestObjectiveInDigest(t *testing.T) {
	t.Parallel()
	a, b := SampleData(), SampleData()
	b.Workspace.Objective = "I want to learn Python"
	if inputsDigest("c0ffee", a) == inputsDigest("c0ffee", b) {
		t.Fatal("objective not covered by the inputs digest")
	}
}

func TestNormalizeObjective(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                           "",
		"   ":                        "",
		"  I want to learn Python  ": "I want to learn Python",
		"Ich möchte Go lernen":       "Ich möchte Go lernen",
		strings.Repeat("ä", 280):     strings.Repeat("ä", 280),
	} {
		if got, err := NormalizeObjective(in); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", in, got, err, want)
		}
	}
	for _, in := range []string{strings.Repeat("a", 281), "Learn Rust\nand Go", "tab\there", "bell\a", "\xff"} {
		if _, err := NormalizeObjective(in); err != ErrInvalidObjective {
			t.Errorf("%q: %v, want ErrInvalidObjective", in, err)
		}
	}
}

// TestGitignoreLinks: the rendered .gitignore ignores attempts and katas as directories and as
// symlinks (git sees a symlink as a file), and the local files under .katalog/local/.
func TestGitignoreLinks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	m := renderDefault(t, "claude-code")
	ws := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	write := func(p, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(ws, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, p), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", m[".gitignore"])
	git("add", ".gitignore")
	git("-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init")
	shared := t.TempDir()
	for _, n := range []string{"attempts", "katas"} {
		if err := os.Symlink(shared, filepath.Join(ws, n)); err != nil {
			t.Fatal(err)
		}
	}
	write(".katalog/local/opencode.json", "{}")
	if out := git("status", "--porcelain"); out != "" {
		t.Errorf("links: git status\n%s", out)
	}
	for _, n := range []string{"attempts", "katas"} {
		os.Remove(filepath.Join(ws, n))
		write(n+"/x/README.md", "x")
	}
	if out := git("status", "--porcelain"); out != "" {
		t.Errorf("directories: git status\n%s", out)
	}
}
