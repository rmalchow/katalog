---
title: "Reviews and questionnaires"
description: "How a submission is judged objective by objective, which review counts, how to ask a person for a review, and the questions and quizzes your agent sends you."
order: 5
---

## Three kinds of review

When you submit, the submission is judged against the kata's objectives. Every check of every
objective gets a verdict: met or not met. An objective is met when all of its checks are. Three
kinds of reviewer can do this, and the web app shows which one did:

| Review | Who writes it | Shown as |
|---|---|---|
| **Agent review** | your own coding agent | self-reported |
| **Platform review** | the instance's AI reviewer, if the instance has AI switched on | trusted |
| **Human review** | one of the kata's authors | reviewer |

When there are several reviews, the one that counts is the newest review of the highest kind: a
human review beats a platform review, and a platform review beats your agent's own. Your attempt's
progress, "3 of 4 objectives met" for example, comes from that review.

## Platform reviews

An instance with an AI provider configured can review submissions itself. Depending on the
instance's setting, this happens automatically on every submission or only when you ask for it
(`katalog review request --ai --wait`, or ask your agent). Daily limits may apply.

To judge your submission, the platform reviewer gets the files you changed, the diff, your commit
messages, and the kata's instructions and objectives. It reads your code; it does not run it. When
a check says "the tests pass", the reviewer takes the claim at face value as long as it fits the
code, because only you could have run them.

Which provider and model the instance uses, and under what data policy, is shown on the
instance's page **AI on this instance** (linked in the footer of the web app).

## Asking a person

You can ask the kata's authors for a human review of your latest submission, with a message if
you like:

```sh
katalog review request --message "Is my use of context idiomatic?"
```

Authors see open requests in their inbox and with `katalog review requests`. Requests are visible
to other signed-in users, like the attempt itself.

## Questionnaires

Sometimes the agent wants to ask you several things at once: what you already know, how confident
you feel, or a short quiz. Instead of a wall of questions in the terminal, it sends you a
**questionnaire**, a small form in the web app at `/q/<id>`. Questions can be single choice,
multiple choice, free text or a scale.

The agent only sees your answers after you press submit. With **Follow your agent** switched on,
the questionnaire opens in your tab by itself; otherwise a notice pops up in the web app.

## Quizzes in katas

A kata can contain up to ten **quizzes**, each sent at a fixed moment: before you start working,
before you submit, or after you passed. Your answers are stored in your attempt as
`answers/<quiz>.yaml`, so they are part of your work like your code.
