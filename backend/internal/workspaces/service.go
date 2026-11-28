package workspaces

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Ref names a persona or agent definition with its title.
type Ref struct {
	Owner, Name, Title string
}

// View is a workspace as the API shows it: the row (ID, CreatedAt, GeneratedCommit, GeneratedAt),
// the owner's current handle, the repository name and clone URL, persona and agent, whether
// generating now would differ from the last generation, and, for Regenerate only, whether a commit
// was written.
type View struct {
	Workspace
	Owner, Name, CloneURL string
	Persona, Agent        Ref
	Outdated              bool
	Changed               bool
}

// row is a workspace joined with everything generation and the view need.
type row struct {
	Workspace
	Name                string
	OwnerHandle         string
	PersonaName         string
	PersonaTitle        string
	PersonaSummary      string
	PersonaInstructions string
	PersonaCommit       string
	AgentName           string
	AgentTitle          string
	AgentSkillsDir      string
	AgentCommit         string
	AgentFiles          []AgentFile `gorm:"serializer:json"`
}

const rowSelect = `SELECT w.*, r.name AS name, u.handle AS owner_handle,
	pr.name AS persona_name, p.title AS persona_title, p.summary AS persona_summary,
	p.instructions AS persona_instructions, p.commit_sha AS persona_commit,
	ar.name AS agent_name, a.title AS agent_title, a.skills_dir AS agent_skills_dir,
	a.commit_sha AS agent_commit, a.files AS agent_files
FROM workspaces w
JOIN repositories r ON r.id = w.id
JOIN users u ON u.id = w.owner_id
JOIN personas p ON p.id = w.persona_id JOIN repositories pr ON pr.id = p.id
JOIN agents a ON a.id = w.agent_id JOIN repositories ar ON ar.id = a.id
WHERE w.owner_id = ?`

// rows reads the owner's workspaces (all, or the one with id), newest first.
func rows(ctx context.Context, tx *gorm.DB, ownerID uuid.UUID, id *uuid.UUID) ([]row, error) {
	q, args := rowSelect, []any{ownerID}
	if id != nil {
		q += " AND w.id = ?"
		args = append(args, *id)
	}
	var out []row
	err := tx.WithContext(ctx).Raw(q+" ORDER BY w.id DESC", args...).Scan(&out).Error
	return out, err
}

// data builds the template data for r with the instance name instName.
func (s *Service) data(r *row, instName string) Data {
	u := s.cfg.PublicURL
	return Data{
		Instance:  InstanceData{Name: instName, URL: u},
		MCPURL:    u + "/mcp",
		GitURL:    u + "/git",
		Workspace: WorkspaceData{Owner: r.OwnerHandle, Name: r.Name, CloneURL: s.Repos.CloneURL(r.OwnerHandle, r.Name), Objective: r.Objective},
		User:      UserData{Handle: r.OwnerHandle},
		Persona: PersonaData{Ref: repos.PlatformOwner + "/" + r.PersonaName, Title: r.PersonaTitle,
			Summary: r.PersonaSummary, Instructions: r.PersonaInstructions},
		Agent: AgentData{Ref: repos.PlatformOwner + "/" + r.AgentName, Title: r.AgentTitle, SkillsDir: r.AgentSkillsDir},
		CLI:   CLIData{Install: s.cfg.CLIInstall},
	}
}

// inputsDigest covers every generation input: core templates, agent commit, template data.
func inputsDigest(agentCommit string, d Data) string {
	b, _ := json.Marshal(d) // Data is strings only; cannot fail
	h := sha256.Sum256([]byte(CoreDigest() + "\n" + agentCommit + "\n" + string(b)))
	return hex.EncodeToString(h[:])
}

func (s *Service) view(r *row, instName string) View {
	return View{
		Workspace: r.Workspace,
		Owner:     r.OwnerHandle,
		Name:      r.Name,
		CloneURL:  s.Repos.CloneURL(r.OwnerHandle, r.Name),
		Persona:   Ref{Owner: repos.PlatformOwner, Name: r.PersonaName, Title: r.PersonaTitle},
		Agent:     Ref{Owner: repos.PlatformOwner, Name: r.AgentName, Title: r.AgentTitle},
		Outdated:  r.InputsDigest == nil || *r.InputsDigest != inputsDigest(r.AgentCommit, s.data(r, instName)),
	}
}

func (s *Service) instanceName(ctx context.Context, tx *gorm.DB) (string, error) {
	inst, err := instance.Get(ctx, tx)
	if err != nil {
		return "", fmt.Errorf("instance settings: %w", err)
	}
	return inst.Name, nil
}

// List returns u's workspaces, newest first; never nil.
func (s *Service) List(ctx context.Context, u *identity.User) ([]View, error) {
	rs, err := rows(ctx, s.DB, u.ID, nil)
	if err != nil {
		return nil, err
	}
	name, err := s.instanceName(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	out := make([]View, len(rs))
	for i := range rs {
		out[i] = s.view(&rs[i], name)
	}
	return out, nil
}

// Get returns u's workspace id; ErrNotFound when it does not exist or is not u's (admins included).
func (s *Service) Get(ctx context.Context, u *identity.User, id uuid.UUID) (*View, error) {
	rs, err := rows(ctx, s.DB, u.ID, &id)
	if err != nil {
		return nil, err
	}
	if len(rs) == 0 {
		return nil, ErrNotFound
	}
	name, err := s.instanceName(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	v := s.view(&rs[0], name)
	return &v, nil
}

// resolve maps a reference (<owner>/<name> or <name>, owner katalog) to the id of a row in the
// index table (personas or agents); ok is false when there is none. Only platform repositories
// resolve.
func resolve(ctx context.Context, tx *gorm.DB, table, ref string) (id uuid.UUID, ok bool, err error) {
	owner, name := repos.PlatformOwner, ref
	if i := strings.IndexByte(ref, '/'); i >= 0 {
		owner, name = strings.ToLower(ref[:i]), ref[i+1:]
	}
	if owner != repos.PlatformOwner {
		return uuid.Nil, false, nil
	}
	var ids []uuid.UUID
	err = tx.WithContext(ctx).Raw(`SELECT x.id FROM `+table+` x JOIN repositories r ON r.id = x.id
		WHERE r.owner_id IS NULL AND r.name = ?`, name).Scan(&ids).Error
	if err != nil || len(ids) == 0 {
		return uuid.Nil, false, err
	}
	return ids[0], true, nil
}

// resolveRefs resolves non-empty persona and agent references; ErrUnknownPersona, ErrUnknownAgent.
func resolveRefs(ctx context.Context, tx *gorm.DB, personaRef, agentRef string) (personaID, agentID uuid.UUID, err error) {
	if personaRef != "" {
		var ok bool
		if personaID, ok, err = resolve(ctx, tx, "personas", personaRef); err == nil && !ok {
			err = ErrUnknownPersona
		}
		if err != nil {
			return
		}
	}
	if agentRef != "" {
		var ok bool
		if agentID, ok, err = resolve(ctx, tx, "agents", agentRef); err == nil && !ok {
			err = ErrUnknownAgent
		}
	}
	return
}

// MaxObjective is the most characters (runes) an objective may have after trimming.
const MaxObjective = 280

// NormalizeObjective trims s and checks it is one line of at most MaxObjective characters without
// control characters (workspace-objective-delete design.md Decision 1); ErrInvalidObjective otherwise.
func NormalizeObjective(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > MaxObjective || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", ErrInvalidObjective
	}
	return s, nil
}

// Create creates u's workspace name for personaRef and agentRef with objective and generates its
// first commit. Errors: ErrInvalidObjective, ErrUnknownPersona, ErrUnknownAgent,
// *repos.InvalidError, repos.ErrExists, repos.ErrGitUnavailable (repository creation or
// generation; the workspace then exists without a generated commit), anything else is internal.
// ponytail: no limit on workspaces per user; add one with the abuse protection the foundation
// proposal lists.
func (s *Service) Create(ctx context.Context, u *identity.User, name, personaRef, agentRef, objective string) (*View, error) {
	objective, err := NormalizeObjective(objective)
	if err != nil {
		return nil, err
	}
	personaID, agentID, err := resolveRefs(ctx, s.DB, personaRef, agentRef)
	if err != nil {
		return nil, err
	}
	r, err := s.Repos.Create(ctx, u, name, repos.KindWorkspace, repos.VisibilityPrivate)
	if err != nil {
		return nil, err
	}
	ws := &Workspace{OwnerID: u.ID, PersonaID: personaID, AgentID: agentID, Objective: objective, GeneratedPaths: []string{}}
	ws.ID = r.ID
	if err := s.DB.WithContext(ctx).Create(ws).Error; err != nil {
		return nil, err
	}
	if _, err := s.generate(ctx, s.DB, u.ID, ws.ID, "Generate workspace"); err != nil {
		return nil, err
	}
	if err := publishUpdated(ctx, s.DB, u.ID, ws.ID); err != nil {
		slog.ErrorContext(ctx, "publish workspace.updated", "err", err) // the workspace exists; only the refresh is lost
	}
	return s.Get(ctx, u, ws.ID)
}

// Regenerate renders u's workspace id again, after replacing persona and agent with the non-empty
// references, and commits when something changed (View.Changed). Regenerations of one workspace
// are serialised by a row lock. Errors as Create, plus ErrNotFound (missing or not u's); no
// repos.ErrExists or InvalidError.
func (s *Service) Regenerate(ctx context.Context, u *identity.User, id uuid.UUID, personaRef, agentRef string) (*View, error) {
	var changed bool
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ws, err := lockOwn(tx, u.ID, id)
		if err != nil {
			return err
		}
		personaID, agentID, err := resolveRefs(ctx, tx, personaRef, agentRef)
		if err != nil {
			return err
		}
		upd := map[string]any{}
		if personaRef != "" {
			upd["persona_id"] = personaID
		}
		if agentRef != "" {
			upd["agent_id"] = agentID
		}
		if len(upd) > 0 {
			if err := tx.Model(ws).Updates(upd).Error; err != nil {
				return err
			}
		}
		changed, err = s.generate(ctx, tx, u.ID, id, "Regenerate workspace")
		if err != nil {
			return err
		}
		return publishUpdated(ctx, tx, u.ID, id)
	})
	if err != nil {
		return nil, err
	}
	v, err := s.Get(ctx, u, id)
	if err != nil {
		return nil, err
	}
	v.Changed = changed
	return v, nil
}

// lockOwn locks u's workspace id for update inside tx; ErrNotFound when it is missing or not u's.
func lockOwn(tx *gorm.DB, ownerID, id uuid.UUID) (*Workspace, error) {
	var ws Workspace
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&ws, "id = ? AND owner_id = ?", id, ownerID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &ws, nil
}

// SetObjective replaces the objective of u's workspace id (design.md Decision 4). It writes no
// commit: the workspace becomes outdated until it is regenerated. The row lock serialises it with
// Regenerate and Delete. Errors: ErrInvalidObjective, ErrNotFound, anything else is internal.
func (s *Service) SetObjective(ctx context.Context, u *identity.User, id uuid.UUID, objective string) (*View, error) {
	objective, err := NormalizeObjective(objective)
	if err != nil {
		return nil, err
	}
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		ws, err := lockOwn(tx, u.ID, id)
		if err != nil {
			return err
		}
		if ws.Objective == objective {
			return nil
		}
		if err := tx.Model(ws).Updates(map[string]any{"objective": objective, "updated_at": time.Now()}).Error; err != nil {
			return err
		}
		return publishUpdated(ctx, tx, u.ID, id)
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, u, id)
}

// Delete deletes u's workspace id with its repository and storage (design.md Decision 5); nothing
// else references a workspace. The owner's open pages get workspace.deleted on commit. Errors:
// ErrNotFound (missing or not u's), repos.ErrGitUnavailable (storage not removed; the workspace
// stays), anything else is internal.
func (s *Service) Delete(ctx context.Context, u *identity.User, id uuid.UUID) error {
	err := s.Repos.Delete(ctx, id, func(tx *gorm.DB) error {
		if _, err := lockOwn(tx, u.ID, id); err != nil {
			return err
		}
		return events.Publish(ctx, tx, events.Event{Type: "workspace.deleted", Users: []uuid.UUID{u.ID}, Data: map[string]any{"workspace": id}})
	})
	if errors.Is(err, repos.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// publishUpdated tells the owner's open pages that workspace id changed.
func publishUpdated(ctx context.Context, db *gorm.DB, owner, id uuid.UUID) error {
	return events.Publish(ctx, db, events.Event{Type: "workspace.updated", Users: []uuid.UUID{owner}, Data: map[string]any{"workspace": id}})
}

func short(sha string) string { return sha[:min(7, len(sha))] }

// generate renders workspace id of owner ownerID from its current inputs, commits the result onto
// main (deleting what the last generation rendered and this one does not) and records the
// generation. It reports whether a commit was written. Git failures, including a ref that kept
// moving, come back as repos.ErrGitUnavailable; a render error is a bug (indexed definitions passed
// the same render on push) and is logged.
func (s *Service) generate(ctx context.Context, tx *gorm.DB, ownerID, id uuid.UUID, message string) (bool, error) {
	rs, err := rows(ctx, tx, ownerID, &id)
	if err != nil {
		return false, err
	}
	if len(rs) == 0 {
		return false, ErrNotFound
	}
	r := &rs[0]
	instName, err := s.instanceName(ctx, tx)
	if err != nil {
		return false, err
	}
	d := s.data(r, instName)
	agentFiles := make([]TemplateFile, len(r.AgentFiles))
	for i, f := range r.AgentFiles {
		agentFiles[i] = TemplateFile{Path: f.Path, Name: f.Template, Text: f.Content}
	}
	files, err := Render(agentFiles, d)
	if err != nil {
		s.log.Error("workspaces: render failed", "workspace", id, "agent", d.Agent.Ref, "err", err)
		return false, fmt.Errorf("render workspace: %w", err)
	}

	rendered := make(map[string]bool, len(files))
	paths := make([]string, len(files))
	for i, f := range files {
		rendered[f.Path] = true
		paths[i] = f.Path
	}
	del := []string{}
	for _, p := range r.GeneratedPaths {
		if !rendered[p] {
			del = append(del, p)
		}
	}

	msg := fmt.Sprintf("%s\n\nPersona: %s (%s)\nAgent: %s (%s)\n", message,
		d.Persona.Ref, short(r.PersonaCommit), d.Agent.Ref, short(r.AgentCommit))
	res, err := s.git.Commit(ctx, id, "refs/heads/main", msg, files, del)
	if errors.Is(err, repos.ErrRefMoved) {
		err = fmt.Errorf("%w: %v", repos.ErrGitUnavailable, err)
	}
	if err != nil {
		return false, err
	}

	now := time.Now()
	digest := inputsDigest(r.AgentCommit, d)
	ws := r.Workspace
	ws.GeneratedCommit, ws.GeneratedPaths, ws.InputsDigest, ws.GeneratedAt = &res.Commit, paths, &digest, &now
	if err := tx.WithContext(ctx).Select("generated_commit", "generated_paths", "inputs_digest", "generated_at", "updated_at").
		Updates(&ws).Error; err != nil {
		return false, err
	}
	return res.Created, nil
}
