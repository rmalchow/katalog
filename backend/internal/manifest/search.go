package manifest

import "strings"

// SearchText is the text indexed for full-text search and embeddings: title, summary, one line
// each for languages, tools, topics and difficulty, prerequisites, objectives (title, description,
// checks) and the learner instructions. Most important first, so a truncating consumer keeps the
// essentials. Teacher instructions, authors, license, estimated time, persona, ids and file paths
// are left out on purpose.
func (m *Manifest) SearchText() string {
	var parts []string
	add := func(s ...string) {
		for _, p := range s {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
	}
	line := func(label string, v []string) {
		if len(v) > 0 {
			add(label + ": " + strings.Join(v, ", "))
		}
	}
	add(m.Title, m.Summary)
	line("Languages", m.Languages)
	line("Tools", m.Tools)
	line("Topics", m.Topics)
	if m.Difficulty != "" {
		add("Difficulty: " + string(m.Difficulty))
	}
	add(m.Prerequisites...)
	for _, o := range m.Objectives {
		add(o.Title, o.Description)
		add(o.Checks...)
	}
	add(m.Instructions.Learner.Content)
	return strings.Join(parts, "\n")
}
