---
title: "Privacy and security"
description: "What Katalog stores about you, what others can see, when an AI model reads your code, cookies and email, and how the CLI and the browser workbench keep credentials."
order: 2
---

This page describes what the Katalog software does. An instance's operator decides some of it (for
example which AI provider is used, if any); the instance's own privacy notice, linked in the web
app's footer where there is one, is the binding text for that instance.

## What Katalog stores

- **Your account**: handle, email address, display name, tagline, your profile settings, and the
  identities you linked if you sign in with another provider. Your password is stored only as a
  salted hash (argon2id).
- **Sessions**: a random token per sign-in, of which only a hash is stored.
- **Your work**: workspaces, attempts and katas as git repositories, your submissions, reviews,
  questionnaire answers and stars.
- **Notifications**, deleted after 180 days.

## What others can see

| What | Who can see it |
|---|---|
| Workspaces | only you (administrators included: nobody else) |
| Attempts, with their code, submissions and reviews | every signed-in user |
| Your profile | public, signed-in users only, or only you, as you choose in your account settings |
| Your activity on your profile | only day counts and streaks, never which katas; you can hide it |
| Your email address | never shown to other users |
| Stats on a kata's page | counts only, no names |

Attempts are visible so that learners can learn from each other and authors can review. There is
no spoiler protection: if you want to solve a kata unseen, don't open other people's attempts.

## When an AI model reads your code

Your own coding agent reads your code, of course; that is between you and its provider.

Katalog itself sends code to an AI model only if the instance has an AI provider configured, and
only for two things:

- **Platform reviews** of a submission: the reviewer gets the files you changed, the diff, your
  commit messages and the kata's instructions and objectives.
- **Kata checks** of a new kata version: the kata's files.

Prompts are not stored; only the parsed result and the usage are kept. The page **AI on this
instance**, linked in the web app's footer, names the provider and models and their data policy
(no data use for training, zero data retention, or a model run locally), and each AI review says
which provider wrote it. Without a configured provider, AI is off and nothing is sent.

## Cookies and email

- Katalog sets **one cookie**: the session cookie, which keeps you signed in. It is `HttpOnly`
  (scripts can't read it), `SameSite=Lax` and `Secure`, and expires after a period of inactivity.
  There are no tracking or advertising cookies.
- The web app stores a few settings in your browser's local storage, such as your theme and, for
  the browser workbench, what is set up in this browser.
- There are **no analytics** and no third-party scripts.
- Katalog emails you for your account (confirming your address, resetting your password) and, if
  you switch them on per type in your notification settings, about notifications. Notification
  emails go only to confirmed addresses.

## The CLI

- The CLI keeps its login in one file, `credentials.json` in its configuration folder (usually
  `~/.config/katalog/`), readable only by you (file mode `0600`).
- Git gets its token through the CLI as a credential helper; the token is never written into git's
  configuration or printed.
- `katalog logout` revokes the login on the server, and the uninstaller removes it all.
- The installer checks the downloaded program against its SHA-256 checksum, and `katalog update`
  checks a signed release manifest.

## The browser workbench

- The machine runs in your browser; your code is compiled and run on your computer.
- **Your agent's login never leaves your browser.** It is kept on a disk in the browser's storage,
  separate from your work, which the page never reads or uploads. The details are in
  [The browser workbench](/docs/learn/browser-workbench/#your-agents-login-stays-in-this-browser).
- The machine reaches the network only through Katalog's relay, which allows Katalog itself and a
  short list of hosts (Anthropic for Claude Code, and package sources) on HTTPS. Connections to
  those hosts are encrypted end to end; the relay can't read them.
- Katalog's own pages under `www` are served cross-origin isolated (the headers
  `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Embedder-Policy: credentialless`),
  which the machine needs for more than one processor core and which also keeps other sites'
  windows apart from Katalog's.

## Your account

You can change your handle, password, profile visibility and notifications in your account
settings. Changing your password signs out your other sessions. There is no self-service account
deletion yet; ask the instance's operator.

## Reporting a security problem

If you find a vulnerability, please report it privately to the instance's operator (see the
imprint) rather than in a public issue.
