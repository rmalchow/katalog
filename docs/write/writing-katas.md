---
title: "Writing a kata"
description: "What a kata is made of: the katalog.yaml manifest, instructions for the learner and the teacher, objectives and their checks, quizzes, and a complete example."
order: 1
---

A kata is a git repository with a manifest file at its root. Everything else in the repository
(code, tests, data, a `go.mod`) is the learner's starting point: when someone starts an attempt,
they get a copy of all of it.

The quickest start is the CLI:

```sh
katalog kata init        # writes katalog.yaml and README.md in this folder
katalog kata validate    # checks the manifest exactly as the server will
```

## The manifest

The manifest is one file at the root of the repository, named `katalog.yaml`, `katalog.yml` or
`katalog.json`. Here is the one of the example kata
[`go-worker-pool`](https://gitlab.rand0m.me/share/katalog/-/tree/main/examples/katas/go-worker-pool),
shortened to two of its three objectives:

```yaml
formatVersion: 1

title: Worker pool with channels
summary: Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled.
authors:
  - name: Alice Example
    email: alice@example.com
license: MIT

languages: [go]
topics: [concurrency, channels, goroutines, context]
difficulty: intermediate
estimatedMinutes: 60
prerequisites:
  - Build and run a small Go program with go run
  - Start a goroutine and send and receive on a channel

instructions:
  learner:
    file: README.md
  teacher:
    file: TEACHER.md

objectives:
  - id: bounded-concurrency
    title: At most N jobs run at the same time
    description: >-
      Run starts a fixed number of worker goroutines and feeds them jobs over a
      channel, instead of starting one goroutine per job.
    checks:
      - Run never executes more than workers jobs at the same time, however many jobs it is given.
      - The number of goroutines Run starts does not grow with the number of jobs.
  - id: all-results
    title: Every job produces exactly one result
    checks:
      - Run returns one result per job, at the same index as the job in the input slice.
      - No result is lost or duplicated when jobs finish in a different order than they started.

suggestedPersona: socratic-questioner
```

### Fields

| Field | Required | Meaning |
|---|---|---|
| `formatVersion` | yes | The manifest format: `1`, or `2` to use quizzes. A format version never changes meaning. |
| `title`, `summary` | yes | One line each. The summary tells a learner what they will practise. |
| `authors` | yes | At least one, each with a `name`, optionally `email` and `url`. |
| `license` | yes | An SPDX identifier in its exact spelling, such as `MIT`, `Apache-2.0` or `CC-BY-SA-4.0`. There is no default. |
| `languages`, `tools` | at least one of them | Lowercase names, such as `go`, `python`, `terraform`, `docker`. They also decide which tools the [browser workbench](/docs/learn/browser-workbench/) attaches. |
| `topics` | yes | At least one, lowercase. |
| `difficulty` | yes | `beginner`, `intermediate` or `advanced`. |
| `estimatedMinutes` | yes | A positive whole number. |
| `prerequisites` | no | What the learner should already be able to do, in plain words. Don't refer to other katas. |
| `instructions.learner` | yes | The lesson itself, as Markdown: `file: README.md`, or `text:` inline. |
| `instructions.teacher` | no | Notes for the agent only: common mistakes, hints to give, what not to give away. |
| `objectives` | yes | At least one; see below. |
| `suggestedPersona` | no | A [persona](/docs/learn/agents/#personas) that suits the kata, such as `beginner-coach`. |
| `quizzes` | no, format 2 only | Up to ten quizzes; see below. |

Validation is strict: an unknown field, a misspelt one or a value of the wrong type is an error,
and every error is reported with its file, line and path (for example `objectives[2].checks`).
For editors, the JSON Schema of each format is served at
`/api/v1/schemas/kata-manifest/v1.json` (and `v2.json`); the first line of the example above makes
editors with the YAML language server use it.

## Objectives and checks

Objectives are what the learner must reach. They are a set, not a sequence: the learner may meet
them in any order. Each objective has an `id` (lowercase letters, digits and dashes, which keeps
tracking it across versions of the kata), a one-line `title`, an optional `description`, and one or
more `checks`.

A **check** is one statement about the learner's work that a reviewer, AI or human, can judge as
true or false by reading the code. There are no executable checks: no test command that decides by
itself. That keeps katas open to any language or tool, including ones without a test framework.

Good checks are specific and observable:

- "Run returns one result per job, at the same index as the job in the input slice." Good: it
  can be verified by reading `Run`.
- "The code is clean." Too vague: two reviewers would disagree.
- "The learner understood channels." Not observable in the code: ask it in a quiz instead.

Your own tests in the repository are welcome; the learner and the agent will run them. A check
may say "the tests in `pool_test.go` pass": a reviewer reading the code can't run them, so the
learner's word that they ran is accepted as long as the code is consistent with it.

## Teacher instructions

`instructions.teacher` is read by the learner's agent, never shown as the lesson. Use it for what a
good tutor would know: where learners usually get stuck, which hint to give first, which concept to
ask about before showing code. The example's `TEACHER.md` is a good model.

## Quizzes (format version 2)

With `formatVersion: 2` a kata can include up to ten quizzes, each sent to the learner as a
[questionnaire](/docs/learn/reviews-and-questionnaires/#questionnaires) at a fixed moment:

```yaml
formatVersion: 2
# …
quizzes:
  - id: prediction
    file: quizzes/prediction.yaml
    when: before_work        # or before_submit, after_pass
```

A quiz file holds a title, an optional intro and up to 30 questions of the types `single`,
`multiple`, `text` and `scale`:

```yaml
title: Before you start
questions:
  - id: unbuffered
    type: single
    prompt: What happens when you send on an unbuffered channel nobody receives from?
    options:
      - { id: blocks, label: The sender blocks }
      - { id: drops, label: The value is dropped }
      - { id: panics, label: The program panics }
  - id: confidence
    type: scale
    prompt: How confident are you with goroutines?
    min: 1
    max: 5
```

Quizzes carry no correct answers; the agent discusses the answers with the learner. The learner's
answers are saved in the attempt as `answers/<quiz>.yaml`, so a format 2 kata must not contain a
path `answers/` itself.

## Next

When the manifest validates, [publish the kata](/docs/write/publishing/).
