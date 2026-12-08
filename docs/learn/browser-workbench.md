---
title: "The browser workbench"
description: "Take katas in a browser tab: a small Linux machine runs inside the page, with your agent, an editor and a terminal. What runs where, what stays in your browser, and the limits."
order: 3
---

The browser workbench is the way to take a kata without installing anything. Press **Open in
browser** on a kata's page, and a small Linux computer starts inside the browser tab, with git, the
kata's language tools and Claude Code. You get a file tree, an editor and terminals, laid out like a
code editor.

![The workbench with a Go kata: the Kata view on the left with the instructions and the three objectives, the kata's README in the editor, the terminal panel below with Claude Code and two shells after katalog start, and the status bar with the sync state, the agent's login, CPUs and memory, and the health of the relay and of Katalog](/docs/img/workbench.webp)

The activity bar on the far left switches between four views: **Kata** (the current kata, its
objectives and submissions, or a picker to choose one), **Files**, **Questions** (questionnaires
from your agent) and **Sync** (what is not on Katalog yet). **Help** in the status bar opens this
page in a new tab.

## What you need

- A **desktop or laptop** computer. Phones and tablets are not supported.
- A current **Chrome or Edge**. The machine needs a WebAssembly feature called JSPI, which these
  browsers have. If yours lacks it, the button is disabled and says why.
- A **normal window**, not a private one: the machine keeps its files in the browser's storage,
  which private windows don't offer.
- About **4 GB of memory** and at least two processor cores are recommended. The setup checks this
  and warns, but lets you go on.
- A **Claude Code** account. Claude Code is the agent available in the browser so far; Codex and
  opencode work with the [CLI](/docs/learn/getting-started/) only.

## Starting it

![The header of a kata page: the version picker, Start attempt, and Open in browser in the workspace learn-go](/docs/img/kata-open-in-browser.webp)

**Open in browser** sits next to **Start attempt** on a kata's page, when you are signed in. On
your own attempt's page it reads **Resume in browser**. The workbench opens the workspace you last
used in this browser; the menu next to the button offers your other workspaces, or a new one.

The first time, Katalog takes you to the workspace's page for a short setup in three steps:

1. **Check**: whether the browser can run the machine, whether the relay (see below) answers, and
   whether there is enough free storage.
2. **Storage**: what will be stored and downloaded, and a request to the browser to keep the data
   even when space runs low ("persistent storage").
3. **Ready**.

![Step 2 of the setup: the sizes of Linux, git and Claude Code, of your workspace, and of the language tools downloaded as needed, and the promise that the agent's login stays in this browser](/docs/img/workbench-setup.webp)

Then the machine boots, which takes a few seconds once its files are cached, and the workbench
opens with the kata of your attempt.

## What runs where

```text
 Your browser tab                                Katalog's servers
 ┌───────────────────────────────────────┐
 │ Linux machine (WebAssembly)           │       /vm/      machine images, read only
 │   Alpine Linux, git, Claude Code      │◄──────          (downloaded in pieces, cached)
 │   language tools: Go, Python, …       │
 │   /work: your workspace and attempts  │
 │   /home/user: the agent's login       │       /relay/   network relay
 │                                       │◄─────►  ├─ katalog.internal → Katalog's api,
 │ Editor, terminals, file tree          │         │   git and MCP server, as you
 └───────────────────────────────────────┘         └─ a short list of internet hosts
        │  browser storage (this computer only)
        ▼
   /work copy, agent home disk, settings
```

- **In the tab**: the whole computer. Linux runs in WebAssembly inside the page; the programs in it
  (git, `go`, `python`, `node`, `java`, `claude`, …) are ordinary ARM64 Linux programs. Your code
  is compiled and run here, on your computer, not on a server.
- **On Katalog's servers**: the machine images, which the page downloads and your browser caches,
  and the **relay**, which gives the machine its network connection. Nothing of yours runs on the
  server.

## Your agent's login stays in this browser

When you sign Claude Code in, its login (`~/.claude/` in the machine) is written to a disk that
exists **only in this browser's storage on this computer**. Katalog's servers never receive it.

What makes that so:

- The agent's home folder, `/home/user`, is a disk of its own, separate from your work in `/work`.
  The page copies and pushes only `/work`; it never reads the contents of the agent's disk, only
  whether it exists and how big it is.
- When Claude Code talks to Anthropic, the machine opens the encrypted (TLS) connection itself. The
  relay passes the encrypted bytes on and cannot read them.
- Every Katalog account in the same browser gets its own agent disk, so someone else signing in to
  Katalog on this browser doesn't get your agent's login.

Signing Claude Code in works like this: Claude Code shows a sign-in link, the workbench offers it
to open in a new tab, you sign in with Anthropic and paste the code shown back into the terminal.

Because the login lives in the browser, **don't set the workbench up on a computer you share**.
To remove the login, use **Sign out of Claude Code in this browser** in the status bar's agent
menu, or **Forget Claude Code login** on the workspace's page.

## The network relay

A web page can't open network connections of its own, so the machine reaches the network through
Katalog's relay, at `/relay/` on the same site. The relay only lets the machine reach:

- **`katalog.internal`**: Katalog itself, that is its api, its git server and its MCP server. The
  relay attaches a short-lived token for your account to these requests, so that `git push` and
  the agent's Katalog tools work as you. The token is made from your browser session when the
  machine connects, kept only in the relay's memory, and revoked when the connection closes. When
  you sign out of Katalog, these requests stop working.
- **A short list of internet hosts, on port 443 (HTTPS) only**: Anthropic's API and sign-in pages
  for Claude Code, and the package sources katas install from (the Go module proxy, Alpine's
  package mirror, PyPI, Maven Central and npm). An instance's administrator can change this list.

Everything else is refused: other websites, addresses on your own network or the server's, IP
addresses typed directly, and anything that is not a TCP connection. Each account may have at most two
machines connected at a time, and connections close after 30 minutes without traffic.

## Your work, and where it is kept

Your workspace and attempts are in `/work` in the machine. The workbench keeps a copy in the
browser's storage, updated within a second of every change, so a reload or a crash loses nothing.

That copy is still only on this computer. Your work is on Katalog once it is **pushed**: the
**Sync** view in the activity bar shows, per repository, whether it has changes not on Katalog yet,
and offers **Commit & push**. Submitting is done by your agent (or `katalog submit` in a terminal).

## Forgetting what is stored

The workspace's page has a card **This browser** that lists what is stored and offers to remove it:

- **Forget Claude Code login** deletes the agent's disk: the login, the shell history and anything
  else in `/home/user`.
- **Forget local copy** deletes the browser's copy of the workspace and its attempts. If some work
  is not on Katalog, the button says so before you confirm.
- **Forget everything in this browser** deletes all the workbench data of your account in this
  browser: copies, disks and settings.
- The downloaded machine images sit in the browser's cache; clear them in the browser's site
  settings.

![The This browser card: the Claude Code login (not signed in yet, so there is nothing to forget), the local copy of the workspace, the downloads in the browser's cache, and the storage state with Forget everything in this browser](/docs/img/workbench-storage.webp)

Browsers may also delete a site's storage on their own when the disk runs low, unless the site was
granted persistent storage. Work that was pushed is safe either way.

## Languages and tools

The machine is built from layers, attached as a kata needs them:

| Layer | Provides | Download (compressed) |
|---|---|---|
| base | Alpine Linux, bash, git, curl, make, Claude Code | about 240 MB |
| go | Go, gofmt, gopls | about 125 MB |
| node | JavaScript, TypeScript, Node.js, npm | about 70 MB |
| python | Python 3, pip, pytest, venv | about 40 MB |
| java | Java (JDK 25), Maven, JUnit | about 130 MB |

Only what the machine actually reads is downloaded, in small pieces: a Go kata with Claude Code
reads about 150 MB the first time, and much less after that. A kata in a language no layer provides
(Rust, say) can't run in the browser yet; the workbench tells you and points you to the CLI.

## Limits

- The machine has 2 GB of memory, one to four processor cores depending on your computer, and a
  4 GB disk for the agent's home.
- It is slower than your own computer: compiling and running tests take noticeably longer than
  natively.
- Only one tab can run a given machine at a time.
- Only Claude Code is available as the agent.

When the workbench is not enough, the [CLI](/docs/learn/getting-started/) runs the same katas on
your own computer, and your pushed work is there too.
