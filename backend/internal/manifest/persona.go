package manifest

import "io/fs"

// PersonaFileNames are the accepted persona manifest names, in the order used in messages.
var PersonaFileNames = []string{"persona.yaml", "persona.yml", "persona.json"}

// Persona is a persona manifest in format version 1: how the AI behaves in a workspace. The
// persona's slug is its repository name, not a field.
type Persona struct {
	Schema        string      `json:"$schema,omitempty"`
	FormatVersion int         `json:"formatVersion"`
	Title         string      `json:"title"`
	Summary       string      `json:"summary"`
	Instructions  Instruction `json:"instructions"`

	File string `json:"-"` // which manifest was loaded, e.g. "persona.yaml"
}

// LoadPersona finds the persona manifest at the root of fsys, decodes and validates it, and
// resolves the instructions. On failure it returns nil and an Errors value.
func LoadPersona(fsys fs.FS) (*Persona, error) {
	var p Persona
	err := load(fsys, PersonaFileNames, map[int]map[string]rule{1: personaRules}, nil, &p, func(d *decoder, file string) {
		if !d.reported()("instructions") {
			d.resolveInstruction(fsys, file, "instructions", &p.Instructions)
		}
		p.File = file
	})
	if err != nil {
		return nil, err
	}
	return &p, nil
}
