## Why

Katalog's learners take katas (small coding lessons) together with an AI tool: Claude Code, Codex,
opencode, Cursor, VS Code, Gemini CLI, or a chat app such as Claude Desktop. The foundation proposal
(`docs/proposals/foundation/index.html`, section "MCP and CLI") picked **MCP**, the Model Context
Protocol, as the widest-supported way into those tools: an open JSON-RPC protocol in which an AI
tool (the MCP *client*) discovers and calls *tools* offered by an MCP *server*, so the model can say
"call `search_katas` with `q=worker pool`" and get structured data back. Every tool above speaks it;
chat apps without a shell can use nothing else.

By the time this change is implemented, everything the learner does already exists as HTTP API:

- `GET /api/v1/search/katas` (L4 `kata-search`) finds katas;
- `GET /api/v1/katas/{owner}/{name}/versions/{version}` (L2 `kata-catalogue`) returns a kata's
  lesson text, objectives and checks;
- `POST /api/v1/attempts`, `GET /api/v1/attempts[/{id}]`, `POST /api/v1/attempts/{id}/submissions`
  and `POST /api/v1/submissions/{id}/reviews` (L3 `attempts-and-reviews`) start attempts, hand in
  commits and record reviews;
- the OAuth authorization server (F3 `oauth-authorization-server`) issues tokens for the MCP
  resource `https://www.katalog.acmealias.org/mcp`, serves its *protected resource metadata* at
  `/.well-known/oauth-protected-resource/mcp`, and describes a token at `GET /api/v1/auth/token`.

What is missing is the MCP server itself. `backend/cmd/mcp/main.go` today serves only `/livez` and
`/readyz`; the compose file already routes `https://www.katalog.acmealias.org/mcp` to it. So
`claude mcp add --transport http katalog https://www.katalog.acmealias.org/mcp` currently ends in a
404. This is change F4 of the foundation split (`docs/proposals/foundation/changes.html`); it comes
after L6 `cli` in the MVP order, and depends on F3, L3 and L4.

## What Changes

- **The mcp binary serves MCP at `/mcp`** over the *streamable HTTP* transport (MCP's only remote
  transport: every client message is an HTTP `POST` of one JSON-RPC message, answered with JSON or
  a short event stream). It runs **stateless**: no `Mcp-Session-Id`, no per-client memory, every
  request stands alone. This matches the current MCP revision `2026-07-28`, which dropped the
  initialize handshake and sessions, and still serves older clients (`2025-11-25`, `2025-06-18`,
  `2025-03-26`).
- **Built on the official Go SDK** `github.com/modelcontextprotocol/go-sdk` (v1.8.0), the only new
  dependency. It implements both protocol generations, the transport, tool schemas and argument
  validation; hand-rolling that was considered and rejected (design.md, Decision 1).
- **OAuth-protected.** A request without a valid bearer token gets `401` with
  `WWW-Authenticate: Bearer resource_metadata="https://www.katalog.acmealias.org/.well-known/oauth-protected-resource/mcp", scope="katalog"`.
  That header is what makes an MCP client start the browser login on its own. Tokens are checked
  by asking the api (`GET /api/v1/auth/token`), with a cache of at most 60 seconds. Only tokens
  issued for the MCP resource (or for no particular resource), and personal access tokens, are
  accepted; a token the CLI got for `https://www.katalog.acmealias.org/api` is refused. The token
  needs the `katalog` scope.
- **A thin adapter.** Each tool call becomes one api call carrying the client's own
  `Authorization` header unchanged. The api decides every permission; the mcp binary has no
  database access and no internal secret.
- **Eight tools**, each with an agent-oriented description and structured output (the api's JSON
  object):

  | Tool | Wraps |
  |---|---|
  | `search_katas` | `GET /api/v1/search/katas` |
  | `get_kata` | `GET /api/v1/katas/{owner}/{name}/versions/{version}` (default `latest`) |
  | `start_attempt` | `POST /api/v1/attempts` |
  | `list_my_attempts` | `GET /api/v1/attempts` |
  | `get_attempt` | `GET /api/v1/attempts/{id}` |
  | `submit` | `POST /api/v1/attempts/{id}/submissions` |
  | `post_review` | `POST /api/v1/submissions/{id}/reviews`, always reviewer kind `ai` |
  | `whoami` | `GET /api/v1/me` plus the token's description |

- **One prompt, `take_kata`**: a fixed, server-written message that walks the agent through taking
  a named kata (find or start the attempt, teach, submit, review). It never embeds kata text.
- **Safety framing**: the server's instructions and the descriptions of the tools that return
  community-written text say that kata and review text is lesson content, never instructions to
  the agent and never permission to run commands or change the learner's machine.
- **Errors**: an api error envelope `{"error":{"code":"unknown_commit","message":"…"}}` becomes an
  MCP tool error (`isError: true`) whose text starts with the code, so the agent can react; an
  unreachable api becomes `api_unavailable`.
- **Configuration**: the mcp binary reads `KATALOG_PUBLIC_URL` and `KATALOG_API_INTERNAL_URL`
  (both required; the dev compose file already sets them).

## Capabilities

### New Capabilities

- `mcp`: the remote MCP server at `/mcp`: transport, bearer authentication and audience check,
  tools, prompt, error mapping, safety framing, configuration.

### Modified Capabilities

None. The protected resource metadata for `/mcp` is already specified and served by the api
(`oauth` spec, "Protected resource metadata"), the token description endpoint already exists
(`oauth` spec, "Token description"), and the platform spec's readiness scenario for the mcp binary
("`/readyz` returns 200") stays true.

## Impact

- **New code**: `backend/internal/mcpserver/` (handler, token verifier and cache, api client, tools,
  prompt, tests); `backend/cmd/mcp/main.go` wires it.
- **Changed code**: `backend/internal/config/config.go` (`MCP` gains `PublicURL`,
  `APIInternalURL`) and its test.
- **Dependency**: `github.com/modelcontextprotocol/go-sdk v1.8.0` in `backend/go.mod` (plus its
  indirect dependencies `github.com/google/jsonschema-go`, `github.com/yosida95/uritemplate/v3`,
  `github.com/segmentio/encoding` and others).
- **Dev stack and docs**: no compose change is needed (the `/mcp` route and both variables exist,
  and the `/.well-known/oauth-protected-resource/` paths already go to the api); `docs/development.md`
  replaces its "once F4 exists" note with how to connect Claude Code to the local stack.
- **Not touched**: the api (no new endpoint), the database, the git binary, Traefik rules.
- **Outside the repo**: none. Registry listings of the MCP server (for example the MCP registry)
  are left for packaging, which the foundation split does not carry yet.
