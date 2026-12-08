---
title: "Publishing a kata"
description: "Create the kata on Katalog, push it with git, publish versions by tagging, and what the instance's AI kata check looks at before a version is listed."
order: 2
---

## Create it

```sh
katalog kata create my-first-kata     # a draft on Katalog, cloned into ~/Katalog/…/katas/
# or, in a folder you already have:
katalog kata create my-first-kata --here
```

A new kata is a **draft**: only you see it, and it can still be deleted
(`katalog kata delete`). Push to it with plain `git push` as often as you like; the CLI set git
up for Katalog's repositories during setup.

## Publish a version

A version is a git tag named `vMAJOR.MINOR.PATCH`:

```sh
git tag v1.0.0
git push origin v1.0.0
```

Katalog validates the manifest at the tagged commit and refuses the push if it is invalid. Version
tags are protected: once published, a version never changes. To fix something, publish
`v1.0.1`. Learners keep the version they started with; new attempts get the latest.

Each version carries its own licence in its manifest, and the kata page shows the latest
version's.

## The kata check

On an instance with AI switched on, each new version first goes through a **kata check** before
it is listed. The check reads the files as text; it never runs, builds or installs anything. It
looks at:

- **before any AI is involved**: secrets (keys, tokens), invisible or direction-changing Unicode
  characters, text hidden in Markdown, and commands that pipe a download into a shell;
- **with the AI model**: whether the checks can be judged from the code, whether the instructions,
  objectives and starter files fit together, whether the kata is plausible, licence and
  attribution, and whether anything in it would make a learner's agent do something harmful.

The outcome is **ok**, **advice** (published, with recommendations for you) or **flagged** (held
until an administrator looks at it). You can run the same check on your pushed `main` before
tagging, and list the results:

```sh
katalog kata check
katalog kata checks
```

On an instance without AI, versions are published at once and marked as not checked.

## After publishing

- **Rename** with `katalog kata rename`; versions, attempts and the kata's short link (`/k/…`) stay.
- Make a kata **private** in its settings tab, so only you can see it and it leaves the catalogue.
- Learners can ask you for a **human review** of their submission. You find the requests in your
  inbox and with `katalog review requests`; your review counts above any AI review.
- The kata page shows stars, attempts and reviews; you see counts, not who.
