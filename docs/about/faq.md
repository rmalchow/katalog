---
title: "Questions and answers"
description: "Short answers to what people ask most: cost, beginners, languages, agents, the browser workbench, privacy and writing katas."
order: 3
---

## Learning

### Do I need to know how to program?

No. Many katas are marked **beginner**, and the **beginner-coach** persona is written for people
who are just starting. Filter the catalogue by difficulty to find them.

### Which languages can I learn?

Any language or tool that has katas. A kata's checks are judged by reading the code, so there is
no restriction to languages with a test framework. In the
[browser workbench](/docs/learn/browser-workbench/#languages-and-tools), Go, JavaScript and
TypeScript, Python and Java are available so far; on your own computer, anything you can install.

### Do I need to install Go (or anything else) to use the CLI?

No. The CLI is a ready-made program; it only needs git. A kata's own language you install when
you take that kata, and your agent can walk you through it. Or use the browser workbench, which
brings the tools along.

### Which coding agent do I need?

Claude Code, Codex or opencode, with an account of its own. In the browser workbench, Claude Code
only, for now. See [Your agent and Katalog](/docs/learn/agents/).

### Does Katalog cost anything?

Katalog itself charges nothing. Your coding agent's usage is billed by its provider, under your
own account with them.

### Can the agent just solve the kata for me?

It could, if you asked it to; it is your agent. The workspace's instructions and the persona tell
it to teach rather than to solve, and the point of a kata is what you can do afterwards. The
reviews judge the submission, not who typed it.

### Can other people see my solutions?

Yes: attempts, with their code and reviews, are visible to every signed-in user. Workspaces are
private. See [Privacy and security](/docs/about/privacy-and-security/#what-others-can-see).

### What is the difference between pushing and submitting?

Pushing saves your work on Katalog; nothing is judged. Submitting hands in a snapshot to be
reviewed against the objectives.

## The browser workbench

### Why doesn't "Open in browser" work in my browser?

The machine needs a WebAssembly feature (JSPI) that current Chrome and Edge have, a desktop
computer, and a normal (not private) window. The button says which of these is missing.

### Is my Claude login sent to Katalog?

No. It is kept in this browser's storage on this computer and never uploaded. See
[the details](/docs/learn/browser-workbench/#your-agents-login-stays-in-this-browser).

### I cleared my browser data. Is my work gone?

What you pushed is on Katalog and comes back when you open the workbench again. What was only in
the browser (unpushed changes, the agent's login) is gone. The **Sync** view shows what is not on
Katalog yet.

### Can I use the workbench on two computers?

Yes. Each browser has its own copy and its own agent login; your pushed work is the same on both.

### Why can't the machine open some website?

The machine can only reach Katalog and a short list of hosts the katas need (Anthropic for Claude
Code, and package sources such as PyPI or npm). See
[The network relay](/docs/learn/browser-workbench/#the-network-relay).

## Writing katas

### Can anyone write a kata?

Anyone with an account. Start with `katalog kata init`, or ask your agent to help you write one.
See [Writing a kata](/docs/write/writing-katas/).

### Who checks my kata before it is listed?

On an instance with AI switched on, each new version goes through an automated
[kata check](/docs/write/publishing/#the-kata-check); a flagged version waits for an
administrator. Without AI, versions are listed at once, marked as not checked.

### Which licence should I choose?

Any licence with an SPDX identifier; the kata won't publish without one. `MIT` and
`CC-BY-SA-4.0` are common choices for lessons.
