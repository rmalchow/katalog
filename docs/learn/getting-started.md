---
title: "Getting started with the CLI"
description: "Install the katalog command on Linux or macOS, let it set everything up, and take your first kata on your own computer."
order: 2
---

The `katalog` command connects your computer, your coding agent and Katalog. One install command
gets it, and the first run sets up the rest. If you would rather not install anything, the
[browser workbench](/docs/learn/browser-workbench/) runs the same lessons in a browser tab.

## What you need

- **Linux or macOS**, on an Intel/AMD (amd64) or ARM (arm64) processor. On Windows, use WSL
  (Windows Subsystem for Linux); the installer says so if you run it elsewhere.
- **git**, version 2.11 or newer. The installer checks for it before it downloads anything. If
  git is missing or too old, it stops and prints the command that installs it on your system
  (`sudo apt install git`, `sudo dnf install git`, `sudo pacman -S git`, or
  `xcode-select --install` on a Mac).
- **curl** or **wget**, and **sha256sum** or **shasum**. Almost every system has these already.
- A **coding agent**: Claude Code, Codex or opencode, with its own account.

You do **not** need Go, or any other programming language, to install Katalog. The CLI is a
single ready-made program. Whatever a kata asks for (Go, Python, Node.js, …) you install only
when you take that kata, and your agent can help you with it.

## Install

Your dashboard on Katalog shows the install command for the instance you use, ready to copy. On
the main instance it is:

```sh
curl -fsSL https://www.ktlg.dev/install.sh | sh
```

The installer:

1. checks that git, curl or wget and a checksum tool are there;
2. downloads the `katalog` program for your system and checks it against its SHA-256 checksum;
3. puts it in `~/.local/bin` (never with `sudo`) and offers to add that folder to your `PATH`;
4. runs `katalog setup` in your terminal.

Prefer to read a script before running it? Download it first:

```sh
curl -fsSL https://www.ktlg.dev/install.sh -o katalog-install.sh
less katalog-install.sh
sh katalog-install.sh
```

## Setup

`katalog setup` asks only what it does not know yet:

- it signs you in through your browser (over SSH, under WSL or without a display it shows a code
  to confirm in any browser instead);
- it asks where to keep your work (by default `~/Katalog`), which coding agent and editor you use,
  and whether your agent may run routine commands without asking each time;
- it sets git up to use Katalog for Katalog's repositories;
- it creates or picks a workspace, clones it and starts your coding agent in it.

Running it again skips whatever is already done.

Everything Katalog clones lives under that one folder, sorted by instance and owner:

```text
~/Katalog/www.ktlg.dev/alice/workspaces/my-workspace
~/Katalog/www.ktlg.dev/alice/attempts/go-worker-pool-1
~/Katalog/www.ktlg.dev/alice/katas/my-first-kata
```

## Your first kata

Start your agent in your workspace with:

```sh
katalog learn
```

Then talk to it: "find me a beginner kata about Python testing", "start that one", "I'm stuck on
the second objective". The agent searches, starts attempts, submits and asks for reviews through
Katalog's MCP server. You can do the same by hand:

| Command | What it does |
|---|---|
| `katalog search <words>` | search the catalogue |
| `katalog start <owner>/<kata>` | start an attempt and clone it |
| `katalog status` | show the attempt's objectives, submissions and local state |
| `katalog submit` | push and submit what you have (inside the attempt folder) |
| `katalog review show` | show the reviews of the latest submission |
| `katalog attempts` | list your attempts |
| `katalog resume` | clone or update one of your attempts |
| `katalog open <page>` | show a Katalog page in your browser |

`katalog help` lists every command; every command takes `--json` for scripts.

## Updating and uninstalling

- `katalog update` updates the CLI from the instance. It checks a signed release manifest first.
  `katalog version --check` only reports whether a newer version is there.
- To remove everything Katalog installed (the login, the git settings, the `PATH` line and the
  program), run the uninstaller. It never touches your `~/Katalog` folder.

```sh
curl -fsSL https://www.ktlg.dev/uninstall.sh | sh
```
