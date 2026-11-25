package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const agentBase = `formatVersion: 1
title: Claude Code
summary: Anthropic's coding agent in the terminal and IDEs.
skillsDir: .claude/skills
files:
  - path: CLAUDE.md
    template: templates/CLAUDE.md.tmpl
  - path: .mcp.json
    template: templates/mcp.json.tmpl
`

// agentRepo is agentBase (or manifest) with both templates present.
func agentRepo(manifest string) []string {
	return []string{"agent.yaml", manifest,
		"templates/CLAUDE.md.tmpl", "@AGENTS.md\n",
		"templates/mcp.json.tmpl", `{"mcpServers": {}}` + "\n"}
}

func TestLoadAgent(t *testing.T) {
	path0 := func(p string) string { return edit(t, agentBase, "path: CLAUDE.md", "path: "+p) }
	tests := []struct {
		name  string
		files []string
		want  string // rendered errors; "" means success
	}{
		{"valid", agentRepo(agentBase), ""},
		{"no files", agentRepo(agentBase[:strings.Index(agentBase, "files:")] + "files: []\n"),
			"agent.yaml:5: files: must have at least 1 item"},
		{"duplicate path", agentRepo(edit(t, agentBase, "path: .mcp.json", "path: CLAUDE.md")),
			`agent.yaml:8: files[1].path: duplicate path "CLAUDE.md" (also files[0].path)`},
		{".GIT element", agentRepo(path0(".GIT/config")),
			"agent.yaml:6: files[0].path: " + msgGeneratedPath},
		{"dot-dot", agentRepo(path0("../x")),
			"agent.yaml:6: files[0].path: " + msgGeneratedPath},
		{"attempts", agentRepo(path0("attempts/x")),
			"agent.yaml:6: files[0].path: " + msgGeneratedPath},
		{"file below file", agentRepo(edit(t, agentBase, "path: .mcp.json", "path: CLAUDE.md/x")),
			`agent.yaml:8: files[1].path: "CLAUDE.md/x" lies below files[0].path "CLAUDE.md", a file`},
		{"directory of file", agentRepo(path0(".mcp.json/x")),
			`agent.yaml:8: files[1].path: ".mcp.json" is a directory of files[0].path ".mcp.json/x"`},
		{"skillsDir", agentRepo(edit(t, agentBase, "skillsDir: .claude/skills", "skillsDir: .git/skills")),
			"agent.yaml:4: skillsDir: " + msgGeneratedPath},
		{"missing template", agentRepo(edit(t, agentBase, "templates/mcp.json.tmpl", "templates/mcp.tmpl")),
			"agent.yaml:9: files[1].template: file not found: templates/mcp.tmpl"},
		{"template is the manifest", agentRepo(edit(t, agentBase, "templates/mcp.json.tmpl", "agent.yaml")),
			"agent.yaml:9: files[1].template: must not be the manifest itself"},
		{"kata manifest only", []string{"katalog.yaml", base},
			"no manifest: expected agent.yaml, agent.yml or agent.json at the repository root"},
		{"version 2", agentRepo(edit(t, agentBase, "formatVersion: 1", "formatVersion: 2")),
			"agent.yaml:1: formatVersion: unsupported format version 2 (supported: 1)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, err := LoadAgent(os.DirFS(dir(t, tt.files...)))
			if got := errText(err); got != tt.want {
				t.Fatalf("got  %q\nwant %q", got, tt.want)
			}
			if err != nil && a != nil {
				t.Error("agent returned with errors")
			}
		})
	}
}

func TestLoadAgentContent(t *testing.T) {
	a, err := LoadAgent(os.DirFS(dir(t, agentRepo(agentBase)...)))
	if err != nil {
		t.Fatal(err)
	}
	if a.File != "agent.yaml" || a.Skills() != ".claude/skills" || len(a.Files) != 2 || a.Files[0].Content != "@AGENTS.md\n" {
		t.Errorf("got %+v", a)
	}

	a, err = LoadAgent(os.DirFS(dir(t, agentRepo(edit(t, agentBase, "skillsDir: .claude/skills\n", ""))...)))
	if err != nil {
		t.Fatal(err)
	}
	if a.SkillsDir != "" || a.Skills() != DefaultSkillsDir {
		t.Errorf("SkillsDir %q, Skills() %q", a.SkillsDir, a.Skills())
	}
}

func TestLoadAgentSymlinkedTemplate(t *testing.T) {
	root := dir(t, agentRepo(agentBase)...)
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "templates", "mcp.json.tmpl")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	_, err := LoadAgent(os.DirFS(root))
	if want := "agent.yaml:9: files[1].template: must not be a symbolic link: templates/mcp.json.tmpl"; errText(err) != want {
		t.Errorf("got  %q\nwant %q", errText(err), want)
	}
}

// generatedPaths is the path table for the generated-path rules. The same literal is copied into
// backend/internal/gitserver/commit_test.go for gitserver.ValidGeneratedPath; keep both in step.
var generatedPaths = map[string]bool{
	".agents/skills/katalog-submit/SKILL.md": true,
	".agents/skills/x/SKILL.md":              true,
	".claude/settings.json":                  true,
	".claude/skills":                         true,
	".gitignore":                             true,
	"AGENTS.md":                              true,
	"attempts-notes.md":                      true,
	"attemptsx":                              true,
	"docs/attempts":                          true,
	"notes/attempts":                         true,
	"x.git":                                  true,
	"":                                       false,
	".":                                      false,
	"../x":                                   false,
	"./x":                                    false,
	".GIT/x":                                 false,
	".claude/skills/katalog-submit/.":        false,
	".git":                                   false,
	".git/x":                                 false,
	"/abs":                                   false,
	"a/":                                     false,
	"a/../b":                                 false,
	"a/.Git/config":                          false,
	"a//b":                                   false,
	"attempts":                               false,
	"attempts/x":                             false,
	"x/.Git/y":                               false,
}

func TestValidGeneratedPath(t *testing.T) {
	for p, want := range generatedPaths {
		if got := validGeneratedPath(p); got != want {
			t.Errorf("validGeneratedPath(%q) = %v, want %v", p, got, want)
		}
	}
}
