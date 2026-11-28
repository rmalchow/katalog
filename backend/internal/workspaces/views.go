package workspaces

import "time"

// ref is the JSON of a persona or agent reference.
type ref struct {
	Owner string `json:"owner"`
	Name  string `json:"name"`
	Title string `json:"title"`
}

// workspaceJSON is a workspace as the API shows it; Changed is set by regenerate only.
type workspaceJSON struct {
	ID              string     `json:"id"`
	Owner           string     `json:"owner"`
	Name            string     `json:"name"`
	Objective       string     `json:"objective"`
	CloneURL        string     `json:"cloneUrl"`
	Persona         ref        `json:"persona"`
	Agent           ref        `json:"agent"`
	GeneratedCommit *string    `json:"generatedCommit"`
	GeneratedAt     *time.Time `json:"generatedAt"`
	Outdated        bool       `json:"outdated"`
	CreatedAt       time.Time  `json:"createdAt"`
	Changed         *bool      `json:"changed,omitempty"`
}

func newWorkspaceJSON(v *View, withChanged bool) workspaceJSON {
	w := workspaceJSON{ID: v.ID.String(), Owner: v.Owner, Name: v.Name, Objective: v.Objective, CloneURL: v.CloneURL,
		Persona: ref(v.Persona), Agent: ref(v.Agent), GeneratedCommit: v.GeneratedCommit,
		GeneratedAt: v.GeneratedAt, Outdated: v.Outdated, CreatedAt: v.CreatedAt}
	if withChanged {
		w.Changed = &v.Changed
	}
	return w
}

// item is a persona or agent in a listing.
type item struct {
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// personaDetail is GET /personas/{owner}/{name}.
type personaDetail struct {
	Owner        string `json:"owner"`
	Name         string `json:"name"`
	Title        string `json:"title"`
	Summary      string `json:"summary"`
	Instructions string `json:"instructions"`
	Commit       string `json:"commit"`
	CloneURL     string `json:"cloneUrl"`
}
