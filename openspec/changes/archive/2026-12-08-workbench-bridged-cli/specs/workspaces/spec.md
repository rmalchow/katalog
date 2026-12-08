## MODIFIED Requirements

### Requirement: Shipped agent definitions
The shipped agent definitions SHALL configure the MCP server named `katalog` at the MCP URL for their tool, SHALL make the tool read `AGENTS.md`, and SHALL place the core skills where the tool discovers them. The Claude Code definition SHALL let the environment variable `KATALOG_MCP_URL`, when set, replace the MCP URL.

#### Scenario: Claude Code workspace
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `CLAUDE.md` importing `AGENTS.md`, `.mcp.json` with an HTTP server `katalog`, `.claude/settings.json` allowing the `katalog` CLI and the `katalog` MCP tools, and the skills under `.claude/skills/`

#### Scenario: MCP URL override
- **WHEN** a workspace is generated for `claude-code` on an instance whose public URL is `https://www.katalog.acmealias.org`
- **THEN** the `katalog` server's URL in `.mcp.json` is `${KATALOG_MCP_URL:-https://www.katalog.acmealias.org/mcp}`

#### Scenario: Codex workspace
- **WHEN** a workspace is generated for `codex`
- **THEN** it contains `.codex/config.toml` with `[mcp_servers.katalog]` and the MCP URL, and no `CLAUDE.md`

#### Scenario: opencode workspace
- **WHEN** a workspace is generated for `opencode`
- **THEN** it contains `opencode.json` with a remote MCP server `katalog` at the MCP URL
