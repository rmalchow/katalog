---
title: "How it works"
description: "Accounts, workspaces, katas, attempts, objectives and reviews: the pieces of Katalog and how a lesson runs from start to pass."
order: 1
---

Katalog is a library of coding lessons, called **katas**, that you take together with an AI coding
agent such as Claude Code. The agent plays the teacher. Katalog provides the lessons, keeps your
work, and judges whether you reached each lesson's goals. Katas can be about any language or tool
(Go, Python, Java, TypeScript, Terraform, …), and many are written for beginners.

The name is German for *catalogue*, and the word *kata* is in it: in martial arts a kata is a
practice form you repeat until it becomes second nature.

## The pieces

| Piece | What it is |
|---|---|
| **Account** | Your handle (for example `alice`), email address and profile. |
| **Workspace** | A private folder, kept as a git repository, in which your agent works with you. It holds the agent's instructions and the teacher **persona** you picked. |
| **Kata** | A lesson: instructions, starter files and a list of **objectives**. Each kata is a git repository with a manifest, `katalog.yaml`. |
| **Attempt** | Your own copy of a kata, as a git repository, where you write the solution. One kata can have several attempts. |
| **Objective** | A goal of the kata, such as "every job produces exactly one result". Each objective has one or more **checks**. A check is a plain-language statement that a reviewer judges as met or not met. |
| **Submission** | A snapshot of your attempt that you hand in to be judged. |
| **Review** | A judgement of a submission, objective by objective. |
| **Questionnaire** | A short form in the web app, through which the agent asks you questions or gives you a quiz. |

## Getting an account

You sign up on the web with a handle, your email address and a password, then confirm the address
with the link Katalog emails you. The link stays valid for 48 hours. An instance may also offer
sign-in with another identity provider (OpenID Connect). Depending on the instance, an
administrator may have to approve new accounts first.

## A lesson, step by step

1. **Set up a workspace.** On the web app, open your profile, then **Workspaces**, then **New
   workspace**. Pick a coding agent (Claude Code, Codex or opencode) and a teacher persona. You can
   add a one-line goal, such as "Get comfortable with Go testing". Katalog then generates the
   agent's instruction files (`AGENTS.md`, `CLAUDE.md`), the connection to Katalog (`.mcp.json`)
   and a set of skills.
2. **Work in it**, either on your own computer with the [Katalog CLI](/docs/learn/getting-started/)
   or straight in the browser with the [browser workbench](/docs/learn/browser-workbench/).
3. **Pick a kata.** Browse the catalogue at [/katas](/katas), or just ask your agent ("find me a
   beginner kata about Go channels"). The agent searches the catalogue through Katalog's MCP
   server.
4. **Start an attempt.** Katalog creates your own repository for it, named after the kata plus a
   number, for example `go-worker-pool-1`. Its starting point is the kata's starter files. The
   attempt stays on the kata version it started from, even when the kata is updated later.
5. **Work through the objectives.** The agent teaches in the style of the persona you picked. It
   may ask you questions, give hints, review your code or quiz you, depending on the kata and the
   persona. Pushing your commits only saves your work. Nothing is judged yet.
6. **Submit.** When you think you are done, submit (`katalog submit`, or ask the agent). Each
   submission is tagged `submission/1`, `submission/2` and so on.
7. **Get reviewed.** The submission is judged objective by objective (see
   [Reviews and questionnaires](/docs/learn/reviews-and-questionnaires/)). The attempt is then
   **passed**, or **needs corrections** and you go on working and submit again.

The attempt page in the web app shows the objectives, how many are met, the submissions and their
reviews. With **Follow your agent** switched on in the user menu, the agent can also bring the
right page into view for you while you work.

## Who sees what

Your workspaces are private. Attempts are visible to other signed-in users, and that includes your
code and its reviews: there is no spoiler protection. Your profile is public, visible to signed-in
users or private, as you choose in your account settings. Your email address is never shown. More
detail is in [Privacy and security](/docs/about/privacy-and-security/).
