## Why

`/legal/ai`, "AI on this instance", is the public page that tells a visitor what this Katalog instance sends to a
language model (an LLM such as `anthropic/claude-sonnet-5.5`, reached through a *provider* such as OpenRouter, or
run by the instance itself, e.g. `ollama` with `qwen3:4b`). The change `ai-provider` built it from the `ai` block of
`GET /api/v1/instance`:

```json
"ai": { "reviews": "on_request", "kataChecks": "on", "provider": "OpenRouter",
        "models": { "review": "anthropic/claude-sonnet-5.5", "kataCheck": "anthropic/claude-haiku-5" },
        "dataPolicy": "zdr", "local": false }
```

Today the page is a plain run of `h2` headings and paragraphs inside the page header band (the framed box with
the breadcrumb row and the title that heads every page, see the "Page header band" requirement):

```
┌ AI on this instance ────────────────────────────────┐
└──────────────────────────────────────────────────────┘
Who
  Requests go to OpenRouter.
  • Platform reviews: anthropic/claude-sonnet-5.5
What is sent
  • Platform reviews (when a learner asks for one): the submission's files, …
  • Kata checks: the kata's text and files, private katas included.
  Nothing that is sent is executed: …
Retention
  The provider keeps no copy after answering.
What this instance stores
  The parsed result, …
More in the instance's privacy policy.
```

Every other page of `www` has moved to the "automation v3" kit look: content in bordered cards (`kt-card`,
`kt-section`), line drawings (`kt-illustration`) where a page benefits from a picture. This page reads like a
leftover. The owner, verbatim: "the 'AI on this instance' page should also be nicer. cards, and maybe illustration
on the headline box".

## What Changes

- **Heading band with a drawing and a lead line.** The band ("headline box") keeps its title and its empty
  breadcrumb row (legal pages have no crumbs, like `/legal/logos`), gains a one-sentence *lede* (the muted line
  under the title that `kt-page` already offers), e.g. "A language model reads submissions to review them and
  katas to check them. It only reads: nothing is ever run.", and a decorative line drawing at the band's end.
- **One new drawing, `read`.** None of the five existing drawings (`desk`, `pick`, `work`, `pass`, `empty`) says
  "a model reads code and runs none of it". `read` is a code sheet under a magnifier, with a chip (the model) beside
  it, drawn under the existing style rule.
- **A kit slot for it.** `kt-page` gets an `[art]` slot: a drawing at the band's right end that never moves the
  title and shrinks at phone width.
- **Cards for the content.** The same facts, nothing dropped, grouped one topic per card:
  - "Provider and models" (outside provider) or "Runs on this instance" (`local: true`);
  - one card per enabled feature, "Platform reviews" and "Kata checks", each saying what is sent, that nothing is
    executed, and the retention;
  - "What this instance stores";
  - the privacy link as one line below the cards.
  Without a configured provider: one muted, dashed card (the kit's empty style) saying nothing is sent.
- **Spec**: the "AI disclosure page" requirement is MODIFIED to add the layout (one card per topic, band with a
  decorative drawing) and a phone-width scenario. The existing scenarios stay true word for word.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `web-app`: "AI disclosure page" gains the card layout, the band drawing and a phone-width scenario.

## Impact

- `frontend/projects/www/src/app/pages/legal-ai/legal-ai.ts` and its spec: rewritten template, new unit specs per
  configuration (off, local, remote with both features, privacy link present and absent).
- `frontend/projects/shared/src/kit/core/illustration.ts`: the `read` drawing (the shared illustration spec covers
  it automatically, `/_kit` shows it automatically).
- `frontend/projects/shared/src/kit/core/page.ts`: the `[art]` slot, with a unit spec.
- `e2e/tests/ai-provider.spec.ts`: unchanged; the texts it asserts ("Nothing is sent to a language model.", "The
  language model runs on this instance's own infrastructure", "Requests go to OpenRouter.") are kept.
- No api, backend or data change.
