# Katalog

An online service for AI-assisted coding lessons: users register, then use a CLI and an MCP server
to take lessons and contribute lessons to a shared library. Any language or tool, beginners
included. The name is German "Katalog" (catalogue) and "kata". It grew out of
`~/Git/gitlab.rand0m.me/share/gocourse/`.

## Layout and stack

```
backend/            Go module: cmd/<binary> (api, mcp, …), internal/, migrations/, scripts/ (what CI runs)
frontend/           Angular app (not created yet)
development/        local stack: `development/dev` is the entry point
docs/               development.md (local stack), proposals/ (shaping)
openspec/           specs and changes
examples/          example katas; `go-worker-pool` is validated by the manifest tests
```

- Go backend, one binary per `backend/cmd/<name>`; the MCP server is its own binary and reaches data
  only through the api. Angular frontend. A CLI for learners comes later.
- Run everything through `development/dev` (`up`, `status`, `logs`, `test`, `check`, …). `test` and
  `check` run `backend/scripts/*.sh`, exactly what CI runs. Details: `docs/development.md`.
- Persistence: PostgreSQL through GORM; primary keys are UUIDs.
- Locally the site is https://www.katalog.acmealias.org, the admin app https://admin.katalog.acmealias.org
  (Traefik on :443, shared with other stacks of the owner's that never run at the same time). The domain
  is `BASE_DOMAIN` in `development/.env`; everything else derives from it.
- Images: own images go to `harbor.rand0m.me/public/`. Never use the owner's work registries
  (`harbor.infra.cvcl.services` etc.): this is a personal project.

## Where truth lives

```
openspec/
  specs/<capability>/spec.md     CURRENT TRUTH. Rewritten in place, never appended to.
  changes/<change>/              In-flight changes: proposal.md, design.md, specs/ deltas, tasks.md
  changes/archive/               Landed changes, kept for provenance
docs/proposals/                  Shaping: broad designs before they become changes (no authority)
```

A spec changes only through an OpenSpec change carrying a delta, which replaces the old requirement
text on archive. Never hand-edit `openspec/specs/`: propose a change (`/opsx:propose`), then archive
it (`/opsx:archive`). Validate with `npx openspec validate --strict`.

## Shaping happens in `docs/proposals/`, before any change exists

An OpenSpec change is for work whose shape is already clear. While something is still being shaped
it lives in `docs/proposals/<name>/` as HTML (`index.html`, linking `../proposal.css`), so it can
carry diagrams and UI sketches. `docs/proposals/index.html` lists the active proposals; update it
when adding or archiving one.

```
docs/proposals/<name>/            index.html: goal, affected surface, proposed solution
        │                         changes.html: the split, dependencies, coverage
        │  shape is clear enough
        ▼
openspec/changes/<change>/        one or more changes split out of the proposal
        │  proposal fully covered by changes
        ▼
docs/proposals/archive/<name>/
```

Split along lines that make each change independently reviewable and archivable. A proposal
transitions **completely**: nothing in it may be left that no change carries. The split is written
first, in `changes.html` (from `docs/proposals/CHANGES-TEMPLATE.html`): per change its name, a brief
why/what, spec deltas (ADD / MODIFIED), what it depends on, carries and settles; then an order
(dependencies and waves) and a coverage check mapping every proposal part and open question to a
change.

**Never read `docs/proposals/archive/`** unless the task is research into past proposals. A shaping
proposal carries no authority: don't open an `openspec/changes/` entry just to hold a discussion, and
don't cite a proposal for code work.

### Shape of a proposal: brief, fixed sections

Start from `docs/proposals/TEMPLATE.html`. Bullets over paragraphs. Sections, in order:

1. **Goal**: what it achieves and why.
2. **Affected components**: backend binaries, ui, cli, mcp; and outside the repo (hosting, DNS,
   registries, package indexes).
3. **New entities and API surfaces**: tables, endpoints, MCP tools, CLI commands, UI pages.
4. **Additional deployments**: new binaries, compose services, infrastructure.
5. **Integration tasks**: routes, secrets, DNS, publishing, CI.
6. **Proposed solution**: the only section that may grow.

## Two registers: specs are terse, changes are verbose

**Spec deltas are normative and short.** State the general rule; never enumerate the particulars it
covers. Concrete instances go in scenarios; real exceptions are recorded as deviations.

**`proposal.md` and `design.md` are explanatory and verbose.** Explain every term of art inline the
first time it appears. Prefer a worked example with real paths, tables and values from this repo
over a definition. Record what was **rejected** and why. Length is not a fault here.

## Working rules

- Implement changes in series, one at a time.
- Stage the work and let the owner review the staged diff before each commit. Never `git commit -a`.
- Push only when asked.
- Secrets live only in untracked files (`development/.env`, `development/traefik.env`), with
  committed `*.example` files. Never ask for secrets in chat; the owner fills those files.
- Each service gets only the environment variables it reads (no shared `env_file`).
