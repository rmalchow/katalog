## Why

Katalog today has no language model of its own. Every judgement a model makes about a learner's work is
made by the **learner's own agent** (Claude Code, Cursor, whatever they run, with whatever model they
picked) and posted as a review of `reviewerKind` `ai`, shown as "self-reported" (reviews spec "Reviewer
kinds"). Published katas reach those agents without anyone but their author having read them. The shaping
proposal `docs/proposals/ai-backend/` closes both gaps with two features: **kata checks** (the server reads a
newly published kata version and reports unclear checks, incoherent text, secrets or prompt injection) and
**platform reviews** (the server reviews a submission and stores a review of the reserved kind `server_ai`,
"platform AI review"). Both need the same foundation, and that foundation is this change: A1 `ai-provider`
of `docs/proposals/ai-backend/changes.html`, wave 1, with no dependency inside the proposal.

What "foundation" means here, concretely:

- **A provider** is the company or server that runs the model and answers HTTP requests: OpenRouter (a
  router that forwards one API to many model vendors), OpenAI, Anthropic, or a model server on the
  operator's own host such as Ollama or vLLM. The instance must be able to switch between them **by
  configuration, not code**: the operator of `ktlg.dev` may choose OpenRouter, a self-hoster may point the
  same binary at the Ollama on their box.
- **The operator configures it in the admin app**, not only through environment variables (owner addition,
  2026-11-28): a new page **AI** under Instance at `https://www.<domain>/admin/ai`, with the API key
  **write-only** (typed once, never shown again) and **encrypted at rest**, changes taking effect **without a
  restart**, every change recorded in a settings history, and environment variables still available as
  locked overrides for infrastructure-as-code.
- **A queue**: model calls take seconds to minutes and cost money, so they never run inside an HTTP request.
  A request queues a **job** (a row in the new table `ai_jobs`), and a **worker** inside the api process
  claims jobs one at a time, exactly like the notification email sender already does with
  `FOR UPDATE SKIP LOCKED` (`backend/internal/notifications/sender.go`).
- **Spend control**: a monthly budget cap in US dollars, with admins notified at a warning threshold (80 %
  by default) and new work refused or held at 100 %.
- **The "nothing runs code" guarantee built into the only path to a model**: no request ever carries tools
  (function calling), untrusted text is fenced with per-request random markers, invisible Unicode is removed
  and reported, and only plain UTF-8 text within size limits is ever sent.
- **Disclosure** instead of per-user consent (decided 3): `GET /api/v1/instance` says which provider and
  data policy the instance uses, and a public page "AI on this instance" explains what is sent where.

This change ships no AI feature a learner can use yet. It is useful on its own nonetheless: an admin can
configure a provider, press **Test connection**, see the spend and the queue, and the disclosure page
exists. Kata checks (B1 `kata-checks`) and platform reviews (C1 `platform-reviews`) each add a job kind on
top of it.

## What Changes

- **Provider abstraction** (`backend/internal/ai/provider/`): one Go interface,
  `Complete(ctx, Request) (Response, error)`, with two clients:
  - `openai`: the OpenAI-compatible `POST {baseUrl}/chat/completions`, the common denominator that
    OpenRouter, OpenAI, Ollama, vLLM and LM Studio all speak. Hand-written HTTP in the style of the existing
    embeddings client (`backend/internal/search/embed.go`).
  - `anthropic`: the native Anthropic Messages API through the official Go SDK, first-class because it
    offers explicit prompt caching, structured outputs and a clear "refusal" stop reason.
  - **No tools, ever**: no request contains `tools`, `tool_choice` or `functions`. Answers are JSON that
    must match a JSON Schema we send; we validate every answer ourselves and make **one repair call** (send
    the validation errors back) before giving up.
  - **Resilience**: per-call timeout, up to 3 tries with exponential backoff on timeouts, HTTP 429 and 5xx,
    then the next model in the operator's ordered list, a **circuit breaker** (stop calling a provider that
    keeps failing, for 60 s), and **no cross-provider fallback**.
- **Untrusted-input primitives** (`backend/internal/ai/untrusted/`), used by B1 and C1 when they build
  prompts: nonce fences (`<untrusted path="pool.go" nonce="9f3c…">`), removal and reporting of invisible
  Unicode, text-only and size filters, a token budget that refuses rather than truncates.
- **Job queue and usage ledger**: table `ai_jobs` (migration `00023_ai_jobs.sql`), worker inside the api
  (lease-based claim with `FOR UPDATE SKIP LOCKED`), an input-digest hook for deduplication, the job kinds
  registered in code by later changes, live event `ai.job.updated`.
- **AI settings** in the instance settings record (migration `00021_ai_settings.sql`): protocol
  (`off` | `openai` | `anthropic`), provider name, base URL, ordered models per task, per-model prices, data
  policy (`none` | `no_training` | `zdr`), timeout, max input tokens, review mode (`off` | `on_request` |
  `on_submit`, default `on_request`), kata checks on/off, quotas (5 reviews per user per day, 1 per
  submission, 10 dry-run checks per author per day), monthly budget cap (no default) and warning threshold
  (80 %), plus a **settings version** so every api process picks up a change with its next job.
- **Write-only API key**, stored as AES-256-GCM ciphertext under `KATALOG_SECRETS_KEY` (32 random bytes,
  base64, from an untracked env file only the api reads); responses show only "set, ends in …4f2a, updated
  at, by". No rotation mechanism is built in: an operator who changes `KATALOG_SECRETS_KEY` re-enters the
  provider key (settled here, see design Decision 6).
- **Environment overrides** `KATALOG_AI_*`, one per field: a set variable wins, and the admin page shows the
  field locked "Set by environment". Inconsistent environment refuses start-up; inconsistent form input is
  refused with 400 `invalid_settings`.
- **Settings history**: table `instance_settings_history` (migration `00022_instance_settings_history.sql`)
  records every change of instance settings, the existing ones and the AI ones, with who, when, which
  fields, old and new value (for the key only the last four characters).
- **Admin endpoints**: `GET|PATCH /api/v1/admin/ai`, `DELETE /api/v1/admin/ai/key`,
  `POST /api/v1/admin/ai/test`, `GET /api/v1/admin/ai/jobs`, `GET /api/v1/admin/instance/history`.
- **Admin app page AI** (`/admin/ai`): the form, the key field, Test connection, spend against the cap, job
  counts and the last jobs, breaker state, last error, change history. The Instance settings page shows its
  own change history too.
- **Budget**: admins are notified (new notification type `ai_budget`) when the month's spend reaches the
  warning threshold and again at 100 %. At 100 % job kinds that declare "fail" (reviews) are refused when
  queued and failed when claimed; kinds that declare "wait" (kata checks) stay queued until the next month
  or a raised cap (settled here).
- **Disclosure**: `GET /api/v1/instance` gains an `ai` block (modes, provider name, models, data policy,
  whether the model runs locally; `off` when unconfigured), and `www` gets a public page **AI on this
  instance** at `/legal/ai`, linked from every page's footer.
- **Data policy mapping**, settled here: for OpenRouter the request carries
  `"provider": {"data_collection": "deny"}` for `no_training` and
  `"provider": {"data_collection": "deny", "zdr": true}` for `zdr`; for Anthropic and other
  OpenAI-compatible backends the policy is the operator's statement about their account and is disclosed,
  not sent.
- **Deployment and development**: `deployment/secrets-key.env.example` and `deployment/ai.env.example`
  wired into the api service only, the real files gitignored; a README section **AI** with the two example
  configurations (OpenRouter, Anthropic direct). The development stack gets the same optional files; AI stays
  **off** by default there, and the design shows how to point it at the stack's Ollama.
- **Tests and CI** never call a real provider: an exported fake provider covers the pipeline, schema repair,
  injection fixtures and the resilience rules.

## Capabilities

### New Capabilities

- `ai-provider`: provider protocols and data-policy mapping, AI settings with env overrides and validation,
  the write-only encrypted key, apply-without-restart, Test connection, structured output with one repair,
  resilience and breaker, the job queue and usage ledger, monthly budget, admin status and jobs,
  untrusted-input handling, the read-only guarantee, retention, the public `ai` block, the fake provider.

### Modified Capabilities

- `platform`: MODIFIED "Validated configuration" (AI and secrets-key variables refuse start-up when
  inconsistent) and "Instance settings" (the AI block, the encrypted key as the one stored secret, the public
  `ai` block); ADDED "Instance settings history".
- `admin-app`: ADDED "AI settings page"; MODIFIED "Instance settings page" (its change history) and "Admin
  layout" (the AI entry under Instance).
- `deployment`: MODIFIED "Production stack" (the secrets key and AI overrides reach the api only).
- `notifications`: ADDED "AI budget notifications".
- `live-events`: ADDED "AI job events".
- `web-app`: ADDED "AI disclosure page".

## Impact

- **Backend**: new packages `backend/internal/ai/` (settings, crypto, queue, worker, budget, breaker, admin
  handlers), `backend/internal/ai/provider/` (interface, `openai`, `anthropic`, model chain with retries and
  repair, `Fake`) and `backend/internal/ai/untrusted/` (fences, invisible Unicode, filters, token budget);
  `backend/internal/instance/` (history recorder, `ai` block hook in the public handler);
  `backend/internal/identity/admin_instance.go` (records history); `backend/internal/config/config.go`
  (`KATALOG_AI_*`, `KATALOG_SECRETS_KEY`); `backend/cmd/api/main.go` (wiring, worker goroutine). Migrations
  `00021_ai_settings.sql`, `00022_instance_settings_history.sql`, `00023_ai_jobs.sql`. New Go dependency
  `github.com/anthropics/anthropic-sdk-go`; `github.com/google/jsonschema-go`, already in the module graph,
  becomes direct.
- **Frontend**: `frontend/projects/admin/src/app/pages/ai/` (new page), `shell/nav.ts` (entry),
  `pages/settings/settings.ts` (history); `frontend/projects/www/src/app/pages/legal-ai/` (disclosure page),
  `app.ts` (footer link), `app.routes.ts`; `frontend/projects/shared/src/models.ts` (types).
- **E2E**: a Playwright spec in `e2e/tests/` for the admin AI page and the disclosure page.
- **Deployment**: `deployment/docker-compose.yml`, `deployment/secrets-key.env.example`,
  `deployment/ai.env.example`, `deployment/README.md`, `.gitignore`; `development/docker-compose.yml`,
  `development/secrets-key.env.example`, `development/ai.env.example`.
- **Outside the repo**: a provider account and API key per instance, chosen by its operator, with a spend
  limit set at the provider too (the outer guard); the instance's privacy page names the provider.
- **Not in this change**: kata checks (B1), platform reviews and their quotas' enforcement (C1), CLI and MCP
  delivery (C2), the Anthropic Batch API (used by B1's re-checks), a separate `katalog-reviewer` binary
  (deferred, see design).
