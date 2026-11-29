package manifest

import (
	"fmt"
	"io/fs"
	"strings"
)

// AgentFileNames are the accepted agent definition manifest names, in the order used in messages.
var AgentFileNames = []string{"agent.yaml", "agent.yml", "agent.json"}

// DefaultSkillsDir is where the core skills go when an agent definition has no skillsDir.
const DefaultSkillsDir = ".agents/skills"

// Agent is an agent definition manifest in format version 1: the files a workspace for one coding
// agent gets, each rendered from a template in the repository. Collisions with the core template
// set are not checked here (the workspaces package owns that set).
type Agent struct {
	Schema        string      `json:"$schema,omitempty"`
	FormatVersion int         `json:"formatVersion"`
	Title         string      `json:"title"`
	Summary       string      `json:"summary"`
	SkillsDir     string      `json:"skillsDir,omitempty"`
	Files         []AgentFile `json:"files"`

	File string `json:"-"` // which manifest was loaded, e.g. "agent.yaml"
}

type AgentFile struct {
	Path     string `json:"path"`
	Template string `json:"template"`
	Content  string `json:"-"` // the template text read from the repository
}

// Skills returns the skills directory: SkillsDir, or DefaultSkillsDir when it is unset.
func (a *Agent) Skills() string {
	if a.SkillsDir == "" {
		return DefaultSkillsDir
	}
	return a.SkillsDir
}

const msgGeneratedPath = "must stay inside the repository, without . or .. elements, a .git element or attempts/"

// LoadAgent finds the agent definition manifest at the root of fsys, decodes and validates it, and
// reads every template. On failure it returns nil and an Errors value.
func LoadAgent(fsys fs.FS) (*Agent, error) {
	var a Agent
	err := load(fsys, AgentFileNames, map[int]map[string]rule{1: agentRules}, nil, &a, func(d *decoder, file string) {
		bad := d.reported()
		if a.SkillsDir != "" && !bad("skillsDir") && !validGeneratedPath(a.SkillsDir) {
			d.addAt("skillsDir", msgGeneratedPath)
		}
		valid := make([]bool, len(a.Files)) // path passed the checks so far
		for i := range a.Files {
			f := &a.Files[i]
			path := fmt.Sprintf("files[%d].path", i)
			switch {
			case bad(path):
			case !validGeneratedPath(f.Path):
				d.addAt(path, msgGeneratedPath)
			default:
				valid[i] = true
				// ponytail: O(n²) over at most 50 files.
				for j, g := range a.Files[:i] {
					switch {
					case !valid[j]:
						continue
					case g.Path == f.Path:
						d.addAt(path, "duplicate path %q (also files[%d].path)", f.Path, j)
					case strings.HasPrefix(f.Path, g.Path+"/"):
						d.addAt(path, "%q lies below files[%d].path %q, a file", f.Path, j, g.Path)
					case strings.HasPrefix(g.Path, f.Path+"/"):
						d.addAt(path, "%q is a directory of files[%d].path %q", f.Path, j, g.Path)
					default:
						continue
					}
					valid[i] = false // one error per path
					break
				}
			}
			if tpath := fmt.Sprintf("files[%d].template", i); !bad(tpath) {
				content, msg := readInstructionFile(fsys, file, f.Template)
				if msg != "" {
					d.addAt(tpath, "%s", msg)
				}
				f.Content = content
			}
		}
		a.File = file
	})
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// validGeneratedPath reports whether p may be written into a workspace: a valid fs path other than
// ".", with no ".git" element in any letter case, and not "attempts" or below it.
// ponytail: duplicate of gitserver.ValidGeneratedPath (the packages must not import each other);
// the path table in agent_test.go is copied into gitserver/commit_test.go so both stay in step.
func validGeneratedPath(p string) bool {
	if !fs.ValidPath(p) || p == "." || p == "attempts" || strings.HasPrefix(p, "attempts/") {
		return false
	}
	for _, elem := range strings.Split(p, "/") {
		if strings.EqualFold(elem, ".git") {
			return false
		}
	}
	return true
}
