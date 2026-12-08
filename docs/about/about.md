---
title: "About Katalog"
description: "What the project is, why it exists, who runs it, and where the source code is."
order: 1
---

Katalog is an online service for learning to code with an AI agent at your side. It is a
**catalogue** of **katas**, short practice lessons, that anyone can take and anyone can write. The
name puts the two together: *Katalog* is German for catalogue.

## Why

AI coding agents are very good at writing code, which makes it easy to stop learning. Katalog turns
the agent around: instead of solving the problem for you, it teaches. The kata says what you should
be able to do at the end; the agent explains, asks, hints and reviews; and Katalog keeps track of
what you reached, objective by objective.

It started from a single course repository for learning Go with an AI tutor: a teacher persona, a
small library of lessons and a log of each run. Katalog is that idea opened up: any language or
tool, any coding agent that speaks MCP, lessons written by the people who use them, and beginners
explicitly welcome.

## Principles

- **Any language, any level.** A kata's checks are statements a reviewer judges, not test
  commands, so a kata can be about Go, Terraform, SQL or writing a good commit message.
- **Your agent, your account.** Katalog works with the agent you already use (Claude Code, Codex,
  opencode) and never handles your agent's credentials.
- **Your work in git.** Workspaces, attempts and katas are ordinary git repositories. You can
  clone them, read their history and take them with you.
- **Nothing installed you don't need.** The CLI is one program without dependencies besides git,
  and the [browser workbench](/docs/learn/browser-workbench/) needs nothing at all.

## Who runs it

Katalog is a personal, non-commercial project. The main instance at
[www.ktlg.dev](https://www.ktlg.dev/) is run by the project's author. There is no company behind
it, no advertising and no tracking. Where an instance has an imprint or a privacy notice, the web
app links them in its footer.

Katalog can also be run by anyone on their own server; its configuration distinguishes a public
service from a self-hosted one, for example in whether profiles are public by default.

## Source code

Katalog's source code, including this documentation, is at
[gitlab.rand0m.me/share/katalog](https://gitlab.rand0m.me/share/katalog). The example kata
[`go-worker-pool`](https://gitlab.rand0m.me/share/katalog/-/tree/main/examples/katas/go-worker-pool)
lives there too.

The browser workbench is built on open-source software; the web app lists it under **Browser
workbench software** in the footer. The app's icons and technology logos are credited under
**Logo credits**.
