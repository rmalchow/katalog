---
title: "Your agent and Katalog"
description: "Which coding agents work with Katalog, how they connect through the MCP server, teacher personas and skills, and following your agent in the browser."
order: 4
---

Katalog does not have an AI teacher of its own. Your coding agent is the teacher. Katalog gives it
the lesson, a teaching style and a set of tools, and keeps the results.

## Supported agents

| Agent | On your computer | In the browser workbench |
|---|---|---|
| Claude Code | yes | yes |
| Codex | yes | not yet |
| opencode | yes | not yet |

Each agent uses its own account with its provider. Katalog never sees that account.

## How the agent talks to Katalog

Your workspace contains a file, `.mcp.json` (or the agent's equivalent), that points the agent at
Katalog's **MCP server**. MCP, the Model Context Protocol, is a standard way to give an AI agent
tools. The address is your instance with `/mcp` appended, for example `https://www.ktlg.dev/mcp`.

The file holds no password or token. The first time the agent connects, Katalog answers that it
needs a login, and the agent opens a Katalog sign-in page in your browser (OAuth). If the
connection drops, reconnect with `/mcp` in Claude Code, `codex mcp login katalog` in Codex, or
`opencode mcp auth katalog` in opencode.

Through the MCP server the agent can, among other things:

- search the catalogue and read a kata (`search_katas`, `get_kata`);
- start an attempt, list and read your attempts (`start_attempt`, `list_my_attempts`, `get_attempt`);
- submit, post its own review, and ask for a platform or human review (`submit`, `post_review`,
  `request_ai_review`, `request_human_review`, `wait_for_review`);
- ask you questions through a questionnaire and wait for the answers (`create_questionnaire`,
  `wait_for_questionnaire`);
- show you a page of the web app (`show_in_browser`).

The agent can only do what you could do yourself with your account.

## Personas

A **persona** is the teaching style written into your workspace's instructions. You pick one when
you create the workspace and can change it later (then regenerate the workspace). Katalog ships
three:

- **beginner-coach**: patient, explains the basics, small steps;
- **socratic-questioner**: answers with questions, so you find the solution yourself;
- **senior-reviewer**: treats you as a colleague and reviews your code like a pull request.

A kata may suggest a persona of its own.

## Skills

The workspace also contains **skills**: short instruction files the agent loads when a task needs
them, such as finding a kata, starting, resuming, submitting, asking for a review, or writing a
kata of your own. You don't have to know them; they are why "submit this" or "find me something
about Rust" just works.

## Regenerating a workspace

When Katalog's generated files change (a new persona, an updated skill, a new goal), regenerate
the workspace: **Regenerate** on its page, or `katalog workspace regenerate` followed by
`git pull`. Regenerating replaces only the generated files; your own files stay.

## Following your agent

Choose **Follow your agent** in the user menu of the web app, and that browser tab follows what
the agent does: when it starts an attempt or sends you a questionnaire, the tab opens the page.
Without it, the agent can't move your tab.
