## Context

`frontend/` is one Angular 22.3 workspace (zoneless, standalone components, signals, Vitest on
jsdom) with two applications, `www` (public site) and `admin`, and shared source in
`frontend/projects/shared/src`, imported as `@katalog/shared` through a TypeScript path mapping
(it is compiled with each app, not built as a library). The web-app and admin-app changes built
every page; this change keeps every page's logic and api calls and replaces how they look.

The visual reference is the owner's other Angular app ("automation v3"). A research pass read it
and wrote a design brief; its substance is folded into this document (sections "Visual language"
to "Charts, later") so nothing depends on the brief file. No v3 code, company name, colour of its
brand, logo or font is carried over (see "Not carried over").

### Terms used below

- **Token**: a CSS custom property holding one design decision, such as
  `--color-border: #dde1e7`. Components write `border: 1px solid var(--color-border)`, never the
  literal colour, so a theme changes a handful of values in one file.
- **Palette token vs. semantic token**: a *palette* token names a colour by what it is
  (`--gray-200`); a *semantic* token names it by what it is for (`--color-border`, "the divider
  between rows"). Only the tokens file may read palette tokens. Dark mode re-points the semantic
  tokens (`--color-border` becomes `#2c333d`) and leaves components alone.
- **Kit**: the shared components and styles under `frontend/projects/shared/src/kit/` and
  `styles/`. A **page** (`frontend/projects/www/src/app/pages/dashboard/dashboard.html`) composes
  kit components and has almost no SCSS of its own.
- **Shell**: the frame around every page: top bar, side navigation, the `<main>` area, footer.
- **Slot**: a place in a kit component where the page puts its own markup, by an attribute.
  `<kt-page heading="Workspaces"><a ktAction actions routerLink="new">New workspace</a></kt-page>`
  puts the link into `kt-page`'s `actions` slot (Angular content projection,
  `<ng-content select="[actions]" />`).
- **Attribute component**: a component whose selector is an attribute on a native element,
  `button[ktAction]`. The element stays a real `<button>` (form submit, keyboard, disabled), and the
  component adds classes and an icon. Used for buttons and list rows.
- **Lucide**: an open-source (ISC licence) icon set; the plain `lucide` package exports each icon
  as data (`IconNode`) plus a `createElement` function that turns it into an `<svg>`.
- **CDK**: `@angular/cdk`, Angular's "component dev kit": unstyled behaviour (menus with keyboard
  handling, overlays positioned next to a trigger, dialogs with a focus trap). The kit styles it.
- **Delayed reveal**: a loading indicator becomes visible only after 300 ms, so fast loads show
  nothing at all instead of a flicker.

### What exists today (the starting point)

- `shared/src/styles/_tokens.scss`: nine colours (`--kt-bg`, `--kt-surface`, `--kt-fg`,
  `--kt-muted`, `--kt-accent`, `--kt-on-accent`, `--kt-danger`, `--kt-ok`, `--kt-border`) in light
  and dark, `--kt-space-1..6`, one radius `0.375rem`, the system font stack. Dark applies under
  `@media (prefers-color-scheme: dark) :root:not([data-theme='light'])` and under
  `:root[data-theme='dark']`. A contrast table heads the file.
- `_forms.scss` styles native elements globally (inputs max 32rem wide, buttons, `.secondary`,
  `.danger`, tables, `<dialog>`, `<details>`); `_layout.scss` has `.stack`, `.cluster`, `.card`,
  `.badge`, `.code`, `.alert`; `_base.scss` has the skip link, focus ring, `.visually-hidden`,
  `.muted`. Over a hundred template places use those classes.
- `shared/src/theme.ts`: `Theme` service, `choice` signal `'system' | 'light' | 'dark'`, stored under
  `localStorage['katalog.theme']`, `data-theme` set on `<html>` (removed for `system`). The inline
  script in both `index.html` files applies a stored `light`/`dark` before Angular boots, so the
  first paint has the right theme.
- Shared components: `kt-confirm-dialog` (native `<dialog>`), `kt-copy-command`, `kt-error-alert`.
  www-only: `www/src/app/ui/status-badge.ts`, `www/src/app/ui/relative-time.ts`.
- Shells: `www/src/app/app.ts` (skip link, `kt-header`, `<main id="main">`, `kt-footer`; after
  every navigation focus moves to `main h1`), `admin/src/app/app.ts` (same without footer).
- Accessibility the redesign must keep: the skip link is the first Tab stop; focus moves to the new
  page's `<h1>` after each navigation; every control has a label; a visible focus indicator.

## Goals / Non-Goals

**Goals:**

- One kit in `shared`, used by both apps, so every page looks the same way without page SCSS.
- A shell with grouped side navigation for signed-in `www` and for `admin`, a lighter public
  layout and a centred auth layout.
- Light, dark and system themes from the same tokens, with no flash of the wrong theme.
- `/attempts` and `/katas/mine` pages from existing api data.
- A `/_kit` page that shows every component in every state.
- Every existing spec scenario of `web-app` and `admin-app` still holds; every unit test passes
  (updated where markup legitimately changes).

**Non-Goals:**

- Charts (recorded below for a later change).
- Backend or api changes; new data on existing pages.
- Angular signal forms: pages keep their typed reactive forms (see Decision 9).
- Localisation: one language (English), strings live in the components.
- A logo. The brand is the instance name in text (`InstanceInfo.instance().name`), with a small
  lucide mark (`kata` icon) in a rounded square; a real logo is the owner's call.

## Worked example: Bob's dashboard, before and after

Bob (`@bob`, role `user`) signs in at `https://www.katalog.acmealias.org/signin` and lands on
`/dashboard`.

**Before** (today): a header row "Katalog · Katas · Dashboard · Workspaces · [System ▾] · @bob ▾",
then `<h1>Dashboard</h1>`, then four `<section class="stack">`s, each with an `<h2>`, a
`<p class="muted">Loading…</p>` that flashes for 80 ms, and a `<ul>` of `.row` lines where the kata
title, `v1.0.0`, a `.badge` "needs corrections", "2 of 3" and "3 hours ago" sit side by side in
the same font size, separated by gaps. Every section has the same hard `#80858f` border.

**After**:

```
┌──────────────────────────────────────────────────────────────────────────────────┐
│ ☰  [▣] Katalog                                                   ◐   (◯ bob ▾)  │ top bar 52px
├───────────────┬──────────────────────────────────────────────────────────────────┤
│▓ LEARN        │  Dashboard                                ← breadcrumb row (empty)│
│▓ ▌⌕ Katas     │  Welcome back, @bob                                               │ kt-page h1
│▓   ▦ Dashb. ◀ │  Your open work at a glance                       ← lede          │
│▓   ◎ Attempts │                                                                   │
│▓ BUILD        │  ┌ ◎ Open attempts ─────────────────────────── [All attempts] ┐  │ kt-section
│▓   ✎ My katas │  │ Go worker pool            [Needs corrections]   2/3 ▬▬▭  › │  │ li[ktRow]
│▓   ⌂ Worksp.  │  │ v1.0.0 · 3 hours ago                                        │  │
│▓ ACCOUNT      │  ├─────────────────────────────────────────────────────────────┤  │
│▓   ◯ Profile  │  │ Rust lifetimes           [In progress]          0/4 ▭▭▭  › │  │
│▓   ⚙ Account  │  └─────────────────────────────────────────────────────────────┘  │
│▓              │  ┌ ✓ Completed attempts ┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┐  │ empty: dashed,
│▓              │  ┆ Nothing completed yet.                                    ┆  │ sunken, muted
│▓              │  └┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┘  │
└───────────────┴──────────────────────────────────────────────────────────────────┘
  ▓ = dark nav column. "Dashboard" is marked current (white veil, aria-current="page").
```

The template that produces the first section (abridged):

```html
<kt-section heading="Open attempts" icon="attempt" [empty]="open().data?.length === 0">
  <a ktAction kind="text" actions routerLink="/attempts">All attempts</a>
  <kt-list label="Open attempts" [state]="state(open())" [error]="open().error" [count]="open().data?.length ?? 0">
    <span empty>No open attempts. <a routerLink="/katas">Find a kata</a></span>
    @for (a of open().data; track a.id) {
      <li ktRow [link]="['/attempts', a.id]">
        {{ a.kata.title }}
        <span secondary>v{{ a.version }} · <kt-time [value]="a.lastActivityAt" /></span>
        <kt-status end [value]="a.status" [map]="ATTEMPT_STATUS" />
        <span end class="kit-num">{{ a.progress.met }}/{{ a.progress.total }}</span>
        <kt-progress end [value]="a.progress.met" [max]="a.progress.total" label="Objectives met" />
      </li>
    }
  </kt-list>
</kt-section>
```

`dashboard.scss` shrinks to nothing; the spec scenario "Open attempt listed" ("needs corrections",
"2 of 3") still holds because the badge text is "Needs corrections" and the progress has the
accessible text "2 of 3" (`kt-progress` renders "2 of 3" as its value text).

## Visual language

### Colour tokens

Palette (light). Cool greys with a faint blue cast, Katalog's existing blue accent `#0b5cad`, and
green/amber/red tones.

| Palette token | Value | | Palette token | Value |
|---|---|---|---|---|
| `--white` | `#ffffff` | | `--blue-50` | `#eaf2fb` |
| `--gray-25` | `#fbfcfd` | | `--blue-100` | `#d3e4f7` |
| `--gray-50` | `#f6f7f9` | | `--blue-600` | `#0b5cad` (Katalog's accent) |
| `--gray-100` | `#eceef2` | | `--blue-700` | `#094a8c` |
| `--gray-200` | `#dde1e7` | | `--green-50` / `-600` / `-700` | `#ecf7ef` / `#1e7d3a` / `#17652f` |
| `--gray-300` | `#c6ccd5` | | `--amber-50` / `-600` | `#fdf6e7` / `#985a00` |
| `--gray-400` | `#9aa3b0` | | `--red-50` / `-600` / `-700` | `#fdeeee` / `#c22f2f` / `#9e2424` |
| `--gray-450` | `#868f9c` | | | |
| `--gray-500` | `#6c7684` | | `--ink-900` | `#15191f` (nav column) |
| `--gray-600` | `#525b68` | | | |
| `--gray-700` | `#3b434e` | | | |
| `--gray-800` | `#262c34` | | | |
| `--gray-900` | `#161a20` | | | |

Semantic tokens, light → dark (dark values are literal, they are not on the light palette):

| Semantic token | Light | Dark | Role |
|---|---|---|---|
| `--color-bg` | gray-50 | `#0e1116` | page background behind sections |
| `--color-surface` | white | `#161a20` | sections, cards, inputs, menus |
| `--color-surface-sunken` | gray-25 | `#1b2027` | list column head, empty sections, chips, code blocks |
| `--color-surface-hover` | gray-100 | `#232932` | row and menu item hover |
| `--color-band-bg` | gray-100 | `#232932` | list toolbar band (filters) |
| `--color-border` | gray-200 | `#2c333d` | section and row dividers |
| `--color-border-strong` | gray-450 | `#626c79` | inputs, neutral button borders (3:1 against surface) |
| `--color-text` | gray-900 | `#e6e9ee` | body text |
| `--color-text-muted` | gray-600 | `#9aa3b0` | labels, ledes, meta |
| `--color-text-inverse` | white | `#0e1116` | text on primary/danger fills |
| `--color-primary` | blue-600 | `#7ab4ff` | primary buttons, focus, current |
| `--color-primary-hover` | blue-700 | `#9cc7ff` | |
| `--color-primary-subtle` | blue-50 | `#16243a` | faint highlight |
| `--color-primary-selected` | blue-100 | `#1d3556` | selected item |
| `--color-link` | blue-600 | `#7ab4ff` | links, text buttons |
| `--color-danger` / `-hover` / `-subtle` | red-600 / red-700 / red-50 | `#f07070` / `#f59a9a` / `#3a1c1c` | |
| `--tone-ok` / `--tone-ok-bg` | green-600 / green-50 | `#5cc47a` / `#15301f` | badges, toasts |
| `--tone-warn` / `-bg` | amber-600 / amber-50 | `#e0a040` / `#33270f` | |
| `--tone-bad` / `-bg` | red-600 / red-50 | `#f07070` / `#3a1c1c` | |
| `--tone-info` / `-bg` | blue-600 / blue-50 | `#7ab4ff` / `#16243a` | |
| `--tone-neutral` / `-bg` | gray-600 / gray-100 | `#aab2bf` / `#232932` | |
| `--color-tooltip-bg` / `-text` | gray-800 / white | `#e6e9ee` / `#161a20` | |
| `--color-skeleton` | gray-100 | `#232932` | skeleton bars |
| `--color-topbar-bg` | white | `#161a20` | top bar |
| `--color-nav-bg` | ink-900 | ink-900 | side nav: dark in both themes |
| `--color-nav-text` / `-muted` | `#d5dae1` / gray-400 | same | nav entries / group labels (6.9:1) |
| `--color-nav-active-bg` | `rgb(255 255 255 / 12%)` | same | white veil = hover/current entry |
| `--color-on-solid` | white | `#0e1116` | glyph inside a filled status disc |

The nav colour is Katalog's own neutral ink, not a brand hue: the v3 nav is its company's navy, and
a darkened Katalog blue would land on the same navy. In dark mode the nav column (`#15191f`) sits
next to a `#0e1116` page and gets a 1px `--color-border` right edge.

Contrast is checked and written into the head of `_tokens.scss` like today (WCAG relative
luminance): text on surface ≥ 14:1, muted on surface ≥ 6:1 (light gray-600 on white: 7.0), each tone
≥ 4.5:1 on its `-bg`, white on `#0b5cad` 6.8:1, `#0e1116` on `#7ab4ff` 8.6:1, borders strong ≥ 3:1
against the surface for inputs (settled in group 1: v3's gray-300 measured 1.6:1, so the strong
border is `#868f9c` light / `#626c79` dark, 3.3:1; amber-600 darkened from `#a56300` to `#985a00`
because warn text measured 4.45:1). `--color-border` (gray-200, 1.3:1) is a divider, not a control
boundary, and is never the only edge of a control.

Code and diff colours (used by `.prose pre` and `kt-copy-command`): keyword blue-700, string
green-700, number amber-600, comment gray-500; only the monochrome code block is built now.

### Typography

**Owner decisions: Katalog's CI font is Roboto Condensed, used for everything** (headings, nav,
buttons, body). **Code, commands and identifiers use JetBrains Mono with ligatures off.**

- **Sans: Roboto Condensed** (variable, weights 100–900, roman and italic) from
  `@fontsource-variable/roboto-condensed` `5.3.0`; **mono: JetBrains Mono** (variable) from
  `@fontsource-variable/jetbrains-mono` `5.3.0`. Both SIL OFL 1.1, self-hosted: both apps'
  `angular.json` `styles` arrays list `@fontsource-variable/roboto-condensed/wght.css`,
  `…/wght-italic.css` and `@fontsource-variable/jetbrains-mono/wght.css`. The build copies the
  `woff2` files next to the CSS; `unicode-range` makes the browser fetch only the subsets a page
  uses (Latin for English). `font-display: swap` comes with fontsource.
- Stacks: `--font-sans: 'Roboto Condensed Variable', system-ui, -apple-system, 'Segoe UI', Roboto,
  'Helvetica Neue', Arial, sans-serif`; `--font-mono: 'JetBrains Mono Variable', ui-monospace,
  SFMono-Regular, Menlo, Consolas, monospace`. `-webkit-font-smoothing: antialiased`.
- **Mono everywhere code-like**: code blocks, inline code, commands (`kt-copy-command`), commit
  hashes, ids and tokens (`kt-identifier`, `kt-props` `mono` values). `code, pre, kbd, samp` and the
  `.kit-mono` utility get `font-family: var(--font-mono); font-variant-ligatures: none;
  font-feature-settings: var(--font-mono-features)` with `--font-mono-features: "liga" 0, "calt" 0`.
  **Ligatures are off** because they confuse beginners: JetBrains Mono would otherwise draw `!=` as
  `≠` and `->` as an arrow, and a learner copies what they see.
- **Scale one step larger than v3's**, because a condensed face reads smaller at the same size
  (v3's body is 14px; Katalog's is 15px):

| Token | Value | Use |
|---|---|---|
| `--font-size-xs` | 0.8125rem (13) | tooltips, nav group labels, nav count badge |
| `--font-size-s` | 0.875rem (14) | labels, hints, meta, breadcrumbs, badges |
| `--font-size-m` | 0.9375rem (15) | body default |
| `--font-size-l` | 1.0625rem (17) | section titles (h2 in a section), brand, h3 |
| `--font-size-xl` | 1.3125rem (21) | h2 outside sections |
| `--font-size-2xl` | 1.625rem (26) | page title h1 |

- Weights 400 / 500 (nav current, buttons, labels) / 600 (headings). Line height 1.5 body, 1.25
  headings.
- **Reading text**: kata instructions and descriptions are rendered Markdown, read for minutes at a
  time, where a condensed face is weakest. `.prose` therefore gets 1.0625rem (17px), line height
  1.65, `letter-spacing: 0.01em` (condensed letters sit tight), a measure of `68ch`, spaced
  headings, `pre` blocks on `--color-surface-sunken` with a 1px border and radius, inline `code` in
  mono at 0.9em on sunken background, tables with `--color-border` rules.

Rejected for the UI face: v3's font pair, and the brief's suggestions Inter / Atkinson
Hyperlegible: not Katalog's CI face. Rejected: Roboto Condensed for headings only with plain Roboto for body
text: the owner wants one CI face everywhere; it is the **fallback** if long-form reading suffers
(only `--font-sans` inside `.prose` would change, to `@fontsource-variable/roboto`). Rejected: the
system font stack alone (what makes today's UI look default); Google Fonts (a third-party request on
every page, and a privacy question the owner would have to answer).

Rejected for mono: **Roboto Mono** (matches the family, but is wide and plain next to a condensed UI
face, and its look-alike glyphs `0/O`, `1/l/I` are less distinct than JetBrains Mono's, which
matters on a coding-lesson site); **IBM Plex Mono** and **Source Code Pro** (fine faces, no
advantage over JetBrains Mono's tall x-height and distinct glyphs); **Fira Code** (built around
ligatures, which are exactly what Katalog switches off).

### Spacing, sizes, radii, shadows, motion

| Token | Value |
|---|---|
| `--space-1..6` | 0.25, 0.5, 0.75, 1, 1.5, 2 rem (4, 8, 12, 16, 24, 32 px) |
| `--radius-s` | 3px (tooltips, menu items, skeleton bars) |
| `--radius-m` | 6px (buttons, inputs, sections, cards, toasts) |
| `--radius-pill` | 999px (badges, avatars, progress) |
| `--shadow-1` | `0 1px 2px rgb(22 26 32 / 0.08)` (dark: `rgb(0 0 0 / .4)`) |
| `--shadow-2` | `0 4px 16px rgb(22 26 32 / 0.16)` (dark: `rgb(0 0 0 / .5)`), floating things only |
| `--control-height` | 2rem: every button, input, select and icon button is 32px tall |
| `--row-min-height` | 2.75rem: list row minimum |
| `--topbar-height` | 3.25rem |
| `--sidenav-width` | 15rem |
| `--content-max-width` | 80rem (signed-in), `--public-max-width` 72rem (public layout) |
| `--section-padding` | 1rem |
| `--transition-fast` | `120ms ease-out` |

Borders are always 1px solid: sections, cards and rows `--color-border`; inputs and neutral buttons
`--color-border-strong`; a danger section `--color-danger`; an *empty* section dashed. Sections and
cards get only a faint `--shadow-section` (light `0 1px 2px rgb(22 26 32 / 0.04), 0 1px 3px rgb(22 26 32
/ 0.06)`, dark `0 1px 2px rgb(0 0 0 / 0.3)`, where the border carries the separation): resting on
the page, not floating. Empty (dashed) sections and lists inside a section get none. Only menus,
toasts, tooltips and dialogs float with `--shadow-2`. (Owner feedback after the first look: fully
flat cards looked unfinished.)

**Focus ring**: `box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent)`
plus the border turning `--color-primary` on controls. Buttons and links show it on
`:focus-visible`, text inputs on `:focus`. Inside a full-width row it is inset
(`inset 0 0 0 2px var(--color-primary)`). Links without a box (inline text links) keep an
`outline: 2px solid var(--color-primary); outline-offset: 2px` on `:focus-visible`, because a
box-shadow on an inline element that wraps lines draws badly. Autofill: `input:autofill` gets
`box-shadow: inset 0 0 0 100vmax var(--color-surface)` and `-webkit-text-fill-color:
var(--color-text)`, so autofilled inputs keep the theme.

**Motion**: three animations only: skeleton pulse (opacity 1 → .5 → 1, 1.4 s), spinner rotation
(0.8 s linear), delayed reveal (`@keyframes kit-reveal { from { visibility: hidden } to { visibility:
visible } }` run as `animation: kit-reveal 0s linear 300ms both`). A global
`@media (prefers-reduced-motion: reduce)` rule sets animation and transition durations to 0.01ms.

### Not carried over from v3

Its brand navy and "navy muted" text, logos, favicon, product and site names, the
"switch to the old UI" link, its font pair (Katalog uses its CI face, see Typography); domain widgets
(cron editors, time booking, currency, secret reveal, document preview, plug-in extension slots,
service probes, per-action permission probes, feature flags); CodeMirror, js-yaml and cron
libraries. Exact pixel constants that existed only to match v3's older UI are simplified; the
principle "nothing jumps" stays.

## Decisions

### 0. One kit for both apps: apps supply navigation, routes and pages only

The owner's rule: `www` and `admin` share components as much as possible. Everything that renders
the same kind of thing lives once in `frontend/projects/shared` (`@katalog/shared`): the shell (top
bar, side navigation, drawer, theme button, user menu, footer with the instance's legal links), the
page header, lists with column heads, filter bar and pager, form fields, states, badges and status
maps, dates, avatars, toasts, dialogs, the danger zone, the not-found page body, error alerts and
copy commands. An application contributes exactly three things:

1. its **navigation definition** (`www/src/app/shell/nav.ts`, `admin/src/app/shell/nav.ts`: a
   `computed` returning `NavSection[]`, the user menu items and the top bar extras such as "Sign in"
   or "Public site");
2. its **routes** (`app.routes.ts`, including `data.layout`);
3. its **page components**, which compose kit parts and carry no SCSS beyond grid placement.

Where the two apps render the same thing differently today, one shared component replaces both:

| Today | Shared replacement |
|---|---|
| admin `table.dense` (in `admin/src/styles.scss`) for users, repositories, OIDC; www `<ul>`s of `.row`s | `kt-list` (rows, or `cols` with a `[head]` for dense data) |
| admin `{{ u.createdAt \| date: 'yyyy-MM-dd' }}`; www `kt-relative-time` | `kt-time` (`mode` relative / date / datetime, the other form as tooltip) |
| www `kt-status-badge` (attempts); admin status as plain text | `kt-status [value] [map]` with `ATTEMPT_STATUS` and `USER_STATUS` maps in `shared/src/statuses.ts` |
| www profile header, admin user header (handle + display name) | `kt-page` with `kt-avatar` in `[media]` |
| two `header.*` files (theme `<select>`, `<details>` vs. plain "Sign out" button) | `kt-shell` + `kt-user-menu` |
| two `not-found` pages | shared `kt-not-found` body inside each app's (one-line) route component |
| `kt-error-alert`, `kt-copy-command` | already shared; restyled |

Both `src/styles.scss` files end as the four `@use` lines of the shared partials and nothing else.

Rejected: an app-specific "admin look" (denser tables, a different header): two looks double the
review and styling work, and density is a list option (`cols`), not an app property.


### 1. Where the kit lives and how it is exported

```
frontend/projects/shared/src/
  styles/_tokens.scss      palette + semantic tokens, light and dark, contrast table
  styles/_base.scss        fonts stack, body, headings, links, focus ring, motion, .visually-hidden,
                           .skip-link, .muted, .kit-num, .prose, keyframes, autofill
  styles/_forms.scss       native input/select/textarea/checkbox/radio look; .kit-form, .kit-grid,
                           .kit-form-actions, .kit-switch, .kit-choices
  styles/_layout.scss      legacy classes (.stack, .cluster, .card, .badge, .code, .alert) re-pointed
                           at the new tokens until group 14 removes the unused ones
  theme.ts                 Theme service (+ next(), label())
  kit/index.ts             re-exports the files and folders below; '@katalog/shared' re-exports it
  kit/icons.ts, icon.ts    registry + <kt-icon>
  kit/tooltip.ts           [ktTooltip]
  kit/shell/               <kt-shell>, <kt-theme-button>, <kt-user-menu>, nav types, route
                           progress, <kt-menu>, Toasts + <kt-toast-region>; shell/index.ts
  kit/core/                action.ts (button[ktAction]), confirm.ts (<kt-confirm>), page.ts, section.ts,
                           card.ts, state.ts, badge.ts, status.ts, props.ts, progress.ts, identifier.ts,
                           time.ts, avatar.ts, not-found.ts; core/index.ts
  statuses.ts              ATTEMPT_STATUS, USER_STATUS maps
  kit/data/                list.ts (<kt-list>, li[ktRow]), filter-bar.ts (<kt-filter-bar>,
                           <kt-search-input>, button[ktToggle]), more.ts, field.ts, danger-zone.ts,
                           dialog.ts, subnav.ts; data/index.ts
  ui/copy-command.ts       kept (restyled), ui/error-alert.ts kept (restyled)
```

The three folders each have their own `index.ts` barrel, so groups that build them in parallel
never edit the same file; `kit/index.ts` re-exports `./shell`, `./core` and `./data` from the
start (as empty barrels until their groups fill them).

Each component is standalone, `ChangeDetectionStrategy.OnPush`, uses signal inputs (`input()`,
`model()`, `output()`), keeps its styles in the component (`styles:` or a sibling `.scss`) using only
semantic tokens, and has a `kt-` selector. Specs sit beside the files (`kit/data/list.spec.ts`) and run
with the `www` tests (the `www` test target already includes `../../shared/src/**/*.spec.ts`).

Rejected: a separate Angular library project (`ng generate library`): it needs its own build step
before the apps build, for code that only these two apps use; the path mapping already works.
Rejected: token names with the `--kt-` prefix (`--kt-color-surface`): no third-party CSS on the
page defines `--color-*`, and the shorter names keep templates readable. The old `--kt-*` names
remain as aliases during the migration (Decision 13).

### 2. Tokens and theme switching

`_tokens.scss` keeps today's mechanism, because it needs no JavaScript for "system":

```scss
@mixin dark { --color-bg: #0e1116; --color-surface: #161a20; /* …every semantic token… */ }
:root { color-scheme: light dark; /* palette, then light semantic tokens */ }
:root[data-theme='light'] { color-scheme: light; }
@media (prefers-color-scheme: dark) { :root:not([data-theme='light']) { @include dark; } }
:root[data-theme='dark'] { color-scheme: dark; @include dark; }
```

`Theme` (`shared/src/theme.ts`) keeps `choice`, the key `katalog.theme`, the stored values and the
`try/catch` around storage, and gains `next()` (System → Light → Dark → System) and
`label(choice)` ("System", "Light", "Dark"). The inline script in both `index.html` files stays as
it is: it applies a stored `light`/`dark` before boot, and "system" is pure CSS, so there is no
flash in any combination.

The control is `<kt-theme-button>` in the top bar: an icon button (`system` → monitor, `light` →
sun, `dark` → moon) with `aria-label` and tooltip "Theme: System. Switch to Light." Each click calls
`theme.next()`. It replaces the `<select>` in both headers.

Rejected: the v3 approach of resolving "auto" in a `ThemeService` through `matchMedia` and always
writing `data-theme`: it needs the inline script to resolve "auto" too, and gains nothing over the
media query. Rejected: keeping the `<select>`: three options for a rarely used setting take more room
in the top bar than one icon, and the cycling button still offers all three choices.

### 3. Icons: `lucide` with an explicit registry

`kit/icons.ts` imports named exports from `lucide` and maps our names to them; `kit/icon.ts` is
`<kt-icon name="delete" />`:

```ts
import { createElement, Trash2, Plus /* … */ } from 'lucide';
export const ICONS = { add: Plus, delete: Trash2, /* … */ } as const;
export type IconName = keyof typeof ICONS;
export const ICON_NAMES = Object.keys(ICONS) as IconName[];   // for /_kit
```

The component has `template: ''`; an `effect` replaces the host's children with
`createElement(ICONS[name] ?? ICONS.info, { 'stroke-width': 2 })`. Host style
`display: inline-flex; width: 1.1em; height: 1.1em; vertical-align: -0.15em`, `svg` 100%, stroke
`currentColor`, so an icon takes the size and colour of the text around it. Decorative by default
(`aria-hidden="true"`); with `label` it is `role="img"` with `aria-label`. `data-icon="<name>"` on
the host for tests. `solid` input: `fill: currentColor; stroke: var(--color-on-solid)` at 1.35em,
which turns `ok` (circle-check) and `alert` (circle-alert) into filled status discs.

Starter registry (our name → lucide export; the implementer checks each name against the installed
version and picks the closest if one was renamed):

| ours | lucide | ours | lucide | ours | lucide |
|---|---|---|---|---|---|
| menu | Menu | add | Plus | sun | Sun |
| home | House | edit | Pencil | moon | Moon |
| search | Search | delete | Trash2 | system | Monitor |
| dashboard | LayoutDashboard | copy | Copy | branch | GitBranch |
| kata | Dumbbell | check | Check | commit | GitCommitHorizontal |
| attempt | Target | close | X | terminal | SquareTerminal |
| my-katas | PenLine | more | Ellipsis | tag | Tags |
| workspace | FolderGit2 | chevron-down/left/right | ChevronDown/Left/Right | eye / eye-off | Eye / EyeOff |
| book | BookOpen | external | ExternalLink | mail | Mail |
| user | User | ok | CircleCheck | circle | Circle |
| users | Users | alert | CircleAlert | approvals | UserCheck |
| account | CircleUser | warn | TriangleAlert | persona | Drama |
| settings | Settings | info | Info | agent | Bot |
| key | KeyRound | question | CircleHelp | repository | FolderGit |
| shield | Shield | clock | Clock | oidc | Fingerprint |
| app | Plug | loader | LoaderCircle | star | Star |
| lock / unlock | Lock / LockOpen | refresh | RefreshCw | download / upload | Download / Upload |
| logout | LogOut | | | | |

Settled in group 1: in lucide 1.70.0 five of these names are deprecated aliases, so the registry
uses the canonical exports of the same icons: `Trash2` → `Trash`, `CircleAlert` →
`CircleExclamationPoint`, `TriangleAlert` → `TriangleExclamationPoint`, `CircleHelp` →
`CircleQuestionMark`, `Fingerprint` → `FingerprintPattern`.

Rejected: `lucide-angular` (a wrapper module whose icon registration is global and whose release
cadence trails Angular majors); importing `* as icons` (bundles all ~1,600 icons); inline SVG files
per icon (copying an icon set by hand). The registry makes swapping the set a one-file change.

### 4. The shell: `<kt-shell>`

Both apps render `<kt-shell>` as their root template. It owns everything around the page:

```html
<!-- www/src/app/app.ts (shape) -->
<kt-shell [brand]="name()" [nav]="nav.sections()" [userMenu]="nav.userMenu()" [layout]="layout()">
  <ng-container topbar>
    @if (!session.me()) { <a ktAction kind="text" routerLink="/signin">Sign in</a> <a ktAction tone="primary" routerLink="/signup">Sign up</a> }
  </ng-container>
  <router-outlet />
</kt-shell>
```

Inputs: `brand` (text), `brandSub` (admin: the instance name, muted), `brandLink` (default `/`),
`nav: NavSection[]`, `userMenu: MenuItem[]`, `layout: 'app' | 'public' | 'auth'`. The shell injects
`Session` and renders **`<kt-user-menu>`** (shared, `kit/shell/user-menu.ts`: `account` icon + `@handle` +
chevron trigger, `aria-label="Account menu"`, a `kt-menu` of the given items) whenever someone is
signed in; the apps only pass the items. The shell also injects `InstanceInfo` and renders the
footer itself (legal links "Imprint", "Privacy" when the instance reports them), in both apps. Types in `kit/shell/nav.ts`:

```ts
export interface NavEntry {
  label: string; icon: IconName;
  link?: string;            // router link; or
  href?: string;            // external (shows the external icon, opens in the same tab)
  exact?: boolean;          // routerLinkActiveOptions exact
  badge?: string | null;    // e.g. "3" or "99+"; badgeLabel is read after it: "3 waiting"
  badgeLabel?: string;
}
export interface NavSection { label?: string; entries: NavEntry[]; }
```

Structure (layout `app`):

- CSS grid, `grid-template-columns: var(--sidenav-width) minmax(0, 1fr)`, rows
  `var(--topbar-height) 1fr`, areas `'top top' 'side content'` (`minmax(0, 1fr)`, not `1fr`, or a
  wide child widens the page on phones). The nav column's dark background is a `::before` in the
  grid area so it runs the whole page height; the `<nav>` itself is `position: sticky; top:
  var(--topbar-height); height: calc(100dvh - var(--topbar-height)); overflow-y: auto`.
- **Skip link** first in the DOM, then the top bar. Same behaviour as today: it focuses the page
  heading (the `<base href>` turns `#main` into a navigation, so it prevents default and focuses).
- **Top bar** (sticky, `--color-topbar-bg`, bottom border): nav toggle (only below 52rem and only
  when `nav` is non-empty; `aria-expanded`, `aria-controls`), brand (a small rounded square in
  `--color-primary` with the `kata` icon in `--color-text-inverse`, then the brand text 16px 600 with
  ellipsis, then `brandSub` muted), spacer, the `topbar` slot, `<kt-theme-button>`.
- **Route progress**: between `NavigationStart` and `NavigationEnd/Cancel/Error`, a 2px
  `--color-primary` bar under the top bar, shown only after the delayed reveal.
- **Side nav** `<nav aria-label="Main">`: padding `12px 8px`; each section's `label` as a 12px
  uppercase, `letter-spacing: .06em`, `--color-nav-muted` heading (`<h2>` is wrong here, it would
  pollute the heading outline; a `<p class="group">` plus `aria-labelledby` on the group's `<ul>`);
  entries are flex rows `icon + label`, padding `7px 12px`, radius 6px, 2px apart; hover and current
  (`routerLinkActive`, `ariaCurrentWhenActive="page"`) get the white veil, current also 500 weight.
  A `badge` is a right-aligned red pill (12px 600, min-width 1.25rem) with the label as sr-only text.
- **Content**: `<main id="main" tabindex="-1">`, padding `24px 32px 12px`, inner max width
  `--content-max-width`, bottom padding `6rem` (room for menus opening near the end). The footer
  below (legal links from `InstanceInfo`), 13px muted, top border.
- **Toast region** mounted once.
- **Focus after navigation**: the shell keeps today's rule: after each `NavigationEnd` except the
  first, `afterNextRender` focuses `main h1` (adding `tabindex="-1"`), else `<main>`. It moves out
  of both `app.ts` files into the shell, so both apps share one implementation.

Layout `public` (signed-out `www`): the same top bar without toggle and without side nav; the
content centred at `--public-max-width`. Layout `auth` (sign-in, sign-up, email links, admin
forbidden/not-configured): no nav; content is a centred column of `24rem` on `--color-bg`, the page
renders its form inside a `kt-section`; the top bar stays (brand + theme) so the user can go home.

Responsive: at `≤ 52rem` one column; the nav becomes a fixed drawer (15rem, under the top bar,
`--shadow-2`) opened by the toggle and closed on entry click, on Escape and on navigation; content
padding 16px. At `≤ 30rem` the user menu shows only its icon (the name is sr-only).

**Which layout**: the app computes it. www: route `data: { layout: 'auth' }` on `/signin`,
`/signup`, `/verify-email`, `/reset-password`; otherwise `'app'` when signed in and `'public'` when
not. admin: `'auth'` for `/forbidden` and `/not-configured`, otherwise `'app'`. The deepest
activated route's data is read on `NavigationEnd` (a small helper in the app).

Rejected: deriving the navigation from the route table (`data: { nav: {...} }` plus a `NavService`
walking `router.config`, as v3 does): both apps have under ten entries, the external entries (Admin,
Public site) and the profile entry (`/<handle>`) are not routes of their own, and an explicit list
in `www/src/app/shell/nav.ts` and `admin/src/app/shell/nav.ts` is shorter than the walker.
Rejected: breadcrumbs derived from routes: only three pages have a meaningful parent; the page
passes them (Decision 5).

### 5. Navigation of each app

www (`www/src/app/shell/nav.ts`, a `computed` from `Session.me()` and `InstanceInfo`), signed in:

```
LEARN     Katas        /katas         search   (exact, see below)
          Dashboard    /dashboard     dashboard
          Attempts     /attempts      attempt
BUILD     My katas     /katas/mine    my-katas
          Workspaces   /workspaces    workspace
ACCOUNT   Profile      /<handle>      user
          Account      /account       account
          Admin        <urls.admin>   shield (href; admins only, when the instance reports one)
```

`/katas/mine` lies under `/katas`, so with plain `routerLinkActive` both "Katas" and "My katas" would
be current there. Rule: an entry is `exact` when another entry's link lies under it; "Katas" is
therefore `exact`, and the kata page `/katas/alice/go-worker-pool` marks no entry. That is
acceptable (the breadcrumb says "Katas / alice / go-worker-pool").

Top bar (signed in): user menu `<kt-menu>` with trigger "◯ bob ▾" (`aria-label="Account menu"`),
items Profile (`/<handle>`), Account (`/account`), Sign out (`session.signOut()`). Signed out:
"Katas" text link, "Sign in" text button, "Sign up" primary (only while sign-up is open, as today).

admin (`admin/src/app/shell/nav.ts`), only for admins (forbidden and not-configured have none):

```
PEOPLE    Users            /users          users
          Approvals        /approvals      approvals   badge = PendingCount.label(), badgeLabel "waiting"
CONTENT   Personas         /personas       persona
          Agents           /agents         agent
          Repositories     /repositories   repository
INSTANCE  Settings         /settings       settings
          OIDC providers   /oidc           oidc
```

Top bar: brand "Katalog admin", `brandSub` = instance name; "Public site" text link with the
external icon (`urls.public`); user menu with the handle, items "Public profile" (href
`<urls.public>/<handle>`) and "Sign out".

### 6. Page head: `<kt-page>`

```
┌───────────────────────────────────────────────────────────────────────┐
│ Katas / alice                              ← crumbs row, always 1.25rem│
│ [media]  Title (h1 24px)  [badges]                [actions] [actions] │
│          Lede (muted; row reserved 1.375rem even when empty)           │
│          [meta] chips                                                  │
└───────────────────────────────────────────────────────────────────────┘
  margin-bottom 24px; then the default slot: a flex column with 24px gap
```

Inputs: `heading` (required; not `title`, which would become the host's native tooltip), `lede`,
`ledePlaceholder` (shown italic muted when `lede` is empty, e.g. "No summary"), `crumbs:
{ label: string; link?: string | readonly unknown[] }[]` (the last crumb is the current page and has
no link; `aria-current="page"`; the row is a `<nav aria-label="Breadcrumb">` with an `<ol>`).
Slots `[media]`, `[badges]`, `[actions]` (right, wrapping), `[meta]`, default. Empty projected parts
take no gap. `kt-page` does not set `document.title`; the existing `TitleStrategy` does.

The default slot is the page body: a column of `kt-section`s 24px apart, a danger zone last.

Rejected: the v3 `error` input that turns the page into a not-found page: Katalog pages already
render the shared not-found component on 404 (spec "Not-found page"), and a load error is a
`kt-state` inside the body. One less mode in the component.

### 7. Content components

APIs are what groups program against; the `/_kit` page shows each.

- **`kt-section`** `heading` (required), `icon?: IconName`, `tone: 'neutral' | 'danger'`,
  `empty: boolean`, `headingLevel: 2 | 3` (default 2). Renders `<section aria-labelledby>` with the
  heading row (min 32px: icon, h2 16px 600, `[actions]` slot right) and the default slot; surface,
  1px border, radius 6px, padding 16px, 12px gap. `tone="danger"`: red border and title. `empty`:
  sunken background, dashed border, muted title and text. The section body sets
  `--kit-bleed: var(--section-padding)`; a `kt-list` inside uses
  `margin-inline: calc(-1 * var(--kit-bleed))` and drops its side borders and radius, so rows run
  edge to edge in the card while text keeps the padding (the single trick that makes lists in cards
  look finished).
- **`kt-card`** `heading`, `icon?`; default slot; `[actions]` pushed to the bottom right
  (`margin-top: auto`), so in a grid of equal-height cards all calls to action line up. Grid class
  `.kit-cards`: `repeat(auto-fill, minmax(16rem, 1fr))`, gap 16px. Used for the home page only.
- **`button[ktAction], a[ktAction]`**: inputs `tone: 'neutral' | 'primary' | 'danger'` (default
  neutral), `kind: 'button' | 'text' | 'icon'` (default button), `icon?: IconName`, `busy: boolean`,
  `disabledReason?: string`. Look: 32px, padding `0 12px`, radius 6px, 1px border, 500 weight, icon +
  label 8px apart. Primary: primary fill, inverse text; neutral: surface, strong border; danger:
  danger fill; `text`: transparent, link colour (danger colour for danger tone); `icon`: 32×32,
  transparent, muted glyph, and the page must give `aria-label`, which also becomes the tooltip.
  `busy`: a spinning `loader` icon replaces `icon`, `aria-busy="true"`, clicks are swallowed.
  `disabledReason`: `aria-disabled="true"` (not `disabled`, so it stays focusable and the tooltip
  can explain), clicks swallowed, reason as tooltip and as an sr-only description. Native
  `[disabled]` still works for plain cases (submit while a form is invalid).
- **`kt-confirm`** (inline confirmation, replaces `kt-confirm-dialog`): inputs `label`,
  `confirmLabel` (e.g. "Delete token laptop git"), `tone` (default danger), `icon?`, `kind` (button
  or text), `busy`; output `confirmed`. First click swaps the button for
  `[✓ confirmLabel] [Cancel]` in place, focus on the confirm button; Escape, Cancel or 8 seconds
  revert, focus returns to the original button. Clicks on the confirm button in its first 400 ms are
  ignored (a double click must not confirm). Nothing is emitted before the second click, which
  keeps the spec rule "nothing is sent until the admin confirms".
- **`kt-state`** `kind: 'loading' | 'empty' | 'error'`, `message?`, `error?: unknown`,
  `retryable` (default true), output `retry`. Loading: four skeleton bars (1.25rem, radius 3px, every second 70% wide, pulsing),
  delayed reveal, `aria-busy="true"`, `aria-label="Loading"`. Empty: a muted paragraph (the
  `message` or the default slot). Error: `kt-error-alert` plus a neutral "Retry" button unless
  `retryable` is false (detecting whether `(retry)` is bound would need Angular internals). Replaces every hand-written "Loading…" paragraph.
- **`kt-error-alert`** (kept, restyled): `role="alert"`, tone-bad text on tone-bad-bg, radius 6px,
  `alert` icon, message from `messageFor` as today.
- **`kt-badge`** `tone: 'neutral' | 'info' | 'ok' | 'warn' | 'bad'`, `icon?`; default slot is the
  text (colour is never the only signal). Pill, padding `0 8px`, line-height 1.5rem, 13px 500.
- **`kt-status`** `value: string | null`, `map: StatusMap` (`Record<string, { label; tone; icon? }>`):
  a `kt-badge` from the map; an unknown value shows as itself in neutral, `null` as "—". Maps in
  `shared/src/statuses.ts`: `ATTEMPT_STATUS` (`in_progress → In progress / info`,
  `submitted → Waiting for review / warn / clock`, `needs_corrections → Needs corrections / bad /
  alert`, `passed → Passed / ok / ok`) and `USER_STATUS` (`active → Active / ok`, `pending →
  Pending approval / warn / clock`, `disabled → Disabled / neutral / lock`; the implementer
  aligns the keys with `UserStatus` in `models.ts`). Replaces www's `kt-status-badge`.
- **`kt-props`** `items: { label: string; value: string | number | null; mono?: boolean; copy?:
  boolean }[]`, `columns: 1 | 2 | 3` (default 2; container query drops to 1 below 32rem). A `<dl>`
  grid; `null` shows "—".
- **`kt-progress`** `value`, `max`, `label`: a 6px pill track on sunken background with a primary
  fill, `role="progressbar"` with `aria-valuenow/max` and `aria-valuetext="2 of 3"`.
- **`kt-identifier`** `value`, `label`, `copy: boolean`: inline mono value on sunken background
  with a thin border and an optional copy icon button (tooltip "Copy <label>"). For handles, commit
  SHAs, token prefixes.
- **`kt-copy-command`** (kept, same `[command]` API, restyled): mono block on sunken surface, muted
  `$` prompt, copy icon button at the right; "Copied" state as today.
- **`kt-time`** `value: string | null` (ISO), `mode: 'relative' | 'date' | 'datetime'` (default
  relative): a `<time datetime>` showing "3 hours ago", "2026-11-25" or "2026-11-25 14:03" (Intl,
  locale `en`, local time zone), the other form as tooltip. Replaces www's `kt-relative-time` and
  admin's `date` pipes.
- **`kt-avatar`** `handle`, `size: 's' | 'l'`: a circle on `--color-primary-subtle` with the
  handle's first letter in `--color-primary`, `aria-hidden` (the handle is always written next to
  it). For profile and user headers.
- **`kt-not-found`**: the not-found body (`kt-page` "Page not found", lede "There is nothing at this
  address.", default slot for extra actions after a "Home" link). Each app's `not-found` route
  component is a one-line template using it (www adds "Browse katas").

### 8. Lists: `kt-list`, `li[ktRow]`, `kt-filter-bar`, `kt-more`

The api pages by cursor (`after` = id of the last row, `limit` 1–100), and several lists are not
paged at all (`GET /api/v1/attempts`, search with `limit=50`). So the kit's list is presentational:
the page keeps its loading logic and URL handling (they exist and are tested) and hands the list its
state.

```html
<kt-list label="Users" [state]="state()" [error]="error()" [busy]="busy()" [count]="users().length"
         [filtered]="hasFilters()" (retry)="load(false)" (clear)="clearFilters()">
  <kt-filter-bar band [active]="hasFilters()" (clear)="clearFilters()">
    <kt-search-input label="Search users" [(value)]="q" (committed)="apply()" />
    <select aria-label="Status" …>…</select>
  </kt-filter-bar>
  <div head>Handle · Name · Role · Status · Joined</div>          <!-- optional column head -->
  @for (u of users(); track u.id) {
    <li ktRow [link]="['/users', u.id]" class="cols">…</li>
  }
  <kt-more foot [shown]="users().length" [hasMore]="more()" [busy]="busy()" (more)="load(true)" />
</kt-list>
```

- **`kt-list`**: `label` (the `<ul>`'s `aria-label`), `state: 'loading' | 'error' | 'ready'`,
  `error`, `busy` (rows stay, a 2px primary bar at the top after the delayed reveal,
  `aria-busy`), `count`, `emptyText` (or the `[empty]` slot), `filtered` (empty text becomes "No
  matches" with a "Clear filters" link, output `clear`), output `retry`. Slots `[band]` (filter bar,
  on `--color-band-bg`), `[head]` (column head: sunken, 13px 600 muted), default (the `<li>` rows,
  projected into the component's `<ul>`), `[foot]` (pager). Frame: surface, 1px border, radius 6px,
  rows separated by `--color-border`. `state = 'loading'` shows `kt-state` loading; `'error'` shows
  `kt-state` error with Retry.
- **`li[ktRow]`**: `link?: string | readonly unknown[]`, `queryParams?`. With a link the row's
  content is wrapped in one `<a>` (whole row clickable, hover background, inset focus ring, trailing
  `chevron-right`). Slots: `[media]` (left, 2.5rem circle or icon), default (the title line, 500
  weight), `[secondary]` (second line, 13px muted, ellipsis), `[end]` (right-aligned cluster:
  badges, numbers with `.kit-num` = `font-variant-numeric: tabular-nums`, a `kt-menu` of row
  actions). Min height `--row-min-height`, padding `8px 16px`. A row carries no edit/delete buttons
  of its own; actions that are not the row link go in `[end]` (a `kt-confirm` or a `kt-menu`).
  Multi-column rows: the page sets `class="cols"` and a `--cols` grid template on the list
  (`style="--cols: 12rem 1fr 6rem 8rem 8rem"`); `[head]` uses the same template; below 48rem the
  columns stack.
- **`kt-filter-bar`** (`role="search"`): `active`, output `clear`. Lays out projected controls in a
  wrapping row on the band; native `select`s get the compact look; the "× Clear" text button at the
  end is always rendered and `visibility: hidden` + `tabindex=-1` while `active` is false, so nothing
  shifts.
- **`kt-search-input`**: `label` (aria-label), `placeholder`, `value` (`model<string>`), output
  `committed` (Enter immediately, otherwise 300 ms after typing stops). Leading `search` icon, a ×
  clear button while non-empty (clears and commits); Escape clears.
- **`button[ktToggle]`**: `pressed` (`model<boolean>`), `aria-pressed`; a checkbox glyph (`check`
  in a box) + label. Only for an **independent** on/off filter ("Not passed yet"); settings use
  `.kit-switch`.
- **`kt-segmented`** `label`, `options: { value; label }[]`, `value` (`model`): one choice out of a
  few, such as All / Open / Completed on `/attempts`. Radio-group semantics (`role="radiogroup"`,
  segments `role="radio"` with `aria-checked`), roving tabindex (only the checked segment is a Tab
  stop; arrow keys move and select, wrapping; Home/End), joined 32px segments sharing their
  borders, the selected one on `--color-primary-selected` with primary border and text, no
  checkbox glyph. Owner feedback: toggles with checkbox boxes used as mutually exclusive choices
  read as "pick any", which they are not. Rejected: native radios styled as segments (equivalent
  semantics, but the hidden-input styling is more CSS than the roving tabindex is code).
- **`kt-more`** (cursor pager): `shown`, `hasMore`, `busy`, output `more`. "Showing 50" on the left
  (`aria-live="polite"`), "Load more" neutral button on the right while `hasMore`.

Rejected: the v3 data-driven list (`source.load({offset, max, filter})`, URL state, page-size select,
numbered pages, remembered filters). Katalog's api has no offsets and no totals, so numbered pages
and "1–25 of 80" cannot be shown; and moving every page's tested loading logic into a generic
`source` would rewrite it all for no visible gain. Rejected: `<table>` for admin lists: rows with a
shared grid template keep one look for rich and dense lists and stack on phones.

### 9. Forms

Pages keep their typed reactive forms (`FormGroup`, `formControlName`, `(ngSubmit)`).

- **`kt-field`** `label`, `hint?`, `error?: string | null`, `required: boolean`, `wide: boolean`.
  It projects one native `input`, `select` or `textarea`; after render it gives the control an `id`
  when it has none, links its `<label for>`, sets `aria-describedby` to the hint and error ids and
  `aria-invalid` while `error` is set. Label 13px 500 muted (a red `*` when required); hint 13px
  muted; error 13px danger with the `alert` icon, `id` for `aria-describedby`. The page decides when
  an error shows (today: after submit or touch), so behaviour does not change.
- Native controls (global, `_forms.scss`): single-line inputs and selects have a fixed
  `height: var(--control-height)` with `box-sizing: border-box` and `font: inherit`, so they line up
  with a 32px button and use the UI face; selects use `appearance: none` and a token-coloured
  chevron; `select[multiple]`, `select[size]` and textarea keep auto height (textarea min 3 rows,
  vertical resize); surface, strong border, radius 6px, focus ring; `max-width` removed (the grid
  sets widths). Controls carry **no margin of their own**: the label-to-control gap belongs to
  `kt-field` and `label > input`, never to the bare element (owner bug report: a global
  `margin-top` pushed the kata page's version select below the "Start attempt" button).
- `.kit-inline`: a wrapping flex row, gap `--space-2`, `align-items: center` (`.kit-inline.end`
  aligns to the bottom when labels sit above the controls). Every place a control stands next to a
  button uses it (version select + "Start attempt", regenerate, role select + Save, create
  repository); `/_kit` shows "control + button inline".
- `.kit-form`: a column with `1.25rem` gap. `.kit-grid`: 12 columns, gap `1.25rem 1rem`, a
  `kt-field` spans 6 by default and 12 when `wide`; a container query stacks below 40rem.
  `.kit-form-actions`: buttons bottom right, primary last.
- `.kit-switch` on `input[type=checkbox]` (`role="switch"`): a track with a sliding knob, for
  settings such as "Password sign-in". `.kit-choices` on a `fieldset` of radios: each option a
  bordered row (title + muted description) whose checked state gets `--color-primary-selected` and
  a primary border; for persona and agent choice and profile visibility.
- Radio groups and checkboxes keep their `fieldset`/`legend`.

Rejected: Angular signal forms (`@angular/forms/signals`, as v3 uses): every page's form logic and
specs would be rewritten in a styling change, and the existing forms work. Rejected: v3's
view/edit form sections (fields shown as text until "Edit"): a behaviour change for the account and
settings pages that no one asked for; possible later. Rejected: `kt-form-errors` (errors collected
under the form): inline errors under the field are what the spec scenarios describe ("the handle
field shows that the handle is taken").

### 10. Toasts, danger zone, menu, dialog, tooltip, sub-navigation

- **Toasts** `inject(Toasts).success('Saved')`, `.info(msg)`, `.error(msg)`; one at a time, others
  queued; 4 s success, 6 s info, 10 s error; hover or focus holds it. Region fixed bottom right
  16px, max width `min(28rem, 100vw - 2rem)`, surface, radius 6px, `--shadow-2`, a 4px left border
  in the tone colour, tone icon, message, × dismiss; `aria-live="polite"`, never moves focus.
  Used for confirmations of writes that leave the page as it is ("Profile saved", "Token deleted",
  "Copied" is not a toast: the copy button shows it). Errors of reads stay inline (`kt-state`), and
  errors of writes stay inline next to the form, because the spec scenarios describe inline
  messages. Rejected: a global HTTP interceptor toasting 5xx: it would duplicate the inline error
  every page already shows.
- **`kt-danger-zone`** `name` (what to type to unlock), `entity` (e.g. "user"). The last section of
  an entity page, `kt-section tone="danger"` with the `alert` icon titled "Danger zone". Locked: the
  header shows "Type `carol` to unlock" and a 16rem input (trimmed, case-insensitive match).
  Unlocked: the input becomes a "Lock" text button with the `lock` icon and the projected
  **`kt-danger-op`**s appear (`heading`, `text`, default slot for the button, right-aligned; a
  divider between ops). Every visit starts locked. Used for admin user: disable or re-enable
  account, reject a pending account.
- **`kt-menu`** (CDK `CdkMenuTrigger`/`CdkMenu`/`CdkMenuItem`): `items: MenuItem[]`
  (`{ label; icon?; link?; href?; run?: () => void; tone?: 'danger'; disabledReason? }`), `label`
  (trigger `aria-label`), default slot = trigger content (default: the `more` icon). Trigger 32px,
  transparent, chevron; panel surface, border, radius 6px, `--shadow-2`, padding 4px, min 12rem;
  items `8px 12px`, radius 3px, hover/focus surface-hover. Keyboard from CDK. Imports
  `@angular/cdk/overlay-prebuilt.css` once (both apps' `angular.json` `styles`).
- **`kt-dialog`** (CDK `Dialog` with a template): `open` (`model<boolean>`), `heading`; default slot
  = body, `[actions]` slot = buttons (bottom right). Focus trap, first field focused, focus returned
  to the opener, Escape and backdrop close. The only modal; only where input is needed. Used for
  "New token" (name, scopes, expiry) on `/account/tokens`; the created token value is then shown
  once in the page with `kt-identifier copy`, as today.
- **`[ktTooltip]`** (CDK `Overlay`, flexible connected position above, fallback below): on hover
  (150 ms delay) and keyboard focus; hides on leave, blur, Escape, scroll; one at a time; adds an
  sr-only description id to `aria-describedby` only when the host has no accessible name of the same
  text. Look: max 18rem, padding `2px 8px`, radius 3px, inverted colours, 12px, `--shadow-1`.
- **`kt-subnav`** `label`, `links: { label; link }[]`: a tab-styled row of router links
  (`aria-current="page"` on the current one, a 2px primary underline). For `/account` (Profile,
  Security, Tokens, Applications), which are child routes. Rejected: WAI-ARIA tabs (`role="tab"` with
  arrow-key focus): these are navigations to URLs, so links are the correct semantics.

### 11. New pages

**`/attempts`** (`www/src/app/pages/attempts/`, signed in, `authGuard`):

```
Attempts                                                  ← kt-page, lede "Every kata you started"
┌──────────────────────────────────────────────────────────────────────────────┐
│ [All|Open|Completed]                                                          │ band: kt-segmented,
├──────────────────────────────────────────────────────────────────────────────┤ one choice
│ Go worker pool              [Needs corrections]     2/3 ▬▬▭      3 hours ago › │
│ alice/go-worker-pool · v1.0.0                                                  │
└──────────────────────────────────────────────────────────────────────────────┘
```

Query param `state` (`open` | `completed` | absent = all) is the component input (route query
params arrive as inputs); the `kt-segmented` All / Open / Completed navigates with `queryParams: { state }` and
`replaceUrl: false`. Request `GET /api/v1/attempts` with `state` when set. Rows link to
`/attempts/<id>`. Empty: "No attempts yet. Find a kata" linking to `/katas`; filtered empty:
"No open attempts" / "No completed attempts". The api is not paged (a learner has dozens), so no
pager; the existing `ponytail:` comment in `backend/internal/attempts/handlers.go` names the
ceiling.

**`/katas/mine`** (`www/src/app/pages/my-katas/`, signed in): `GET /api/v1/katas?owner=<handle>`
with `limit=50` and `after` for "Load more" (`kt-more`), including drafts. Rows: title (or the name
for a draft without a published version) linking to `/katas/<owner>/<name>` (a draft without a
version has no public page: no link), second line `owner/name · v1.2.0` or "draft", `[end]` a
"Draft" neutral badge and the counts "12 started · 5 passed" from
`GET /api/v1/katas/{owner}/{name}/attempts?limit=1`, fetched per published kata of the loaded page
(the same N+1 the dashboard does, same `ponytail:` comment). Header action: none; an info section
"Write a kata" with `kt-copy-command` `katalog kata init my-kata` and a link to the manifest docs
when the instance has them (it does not today: just the command). The route is declared before
`katas/:owner/:name`; there is no clash (two segments against three), and `mine` is not a handle
path because handles live at the top level.

The dashboard's "My katas" section stays (spec "Dashboard") and gains a "All my katas" action to
`/katas/mine`; "Open attempts" gains "All attempts" to `/attempts`.

Rejected: dropping these pages for links into existing ones (`/katas?owner=bob` would hide drafts,
because search never returns drafts; `/dashboard#attempts` is not a list one can filter).
Rejected: a backend endpoint for per-kata counts in the listing: it would remove the N+1, but no
author has many katas yet; the comment names the upgrade path.

### 12. `/_kit`

`www/src/app/pages/kit/` at route `_kit` (title "Kit", before `:handle`; handles cannot contain
`_`). Not linked from any navigation, no guard. It renders in whatever layout the visitor's session gives
(signed in: inside the side navigation, which is the more useful view). Sections, one per component: tokens (swatches of every semantic token with its
name), type scale, icons (every `ICON_NAMES` entry with its name), buttons (every tone × kind,
busy, disabled with reason, `.demo-focus` forcing the focus look), confirm, badges, states
(loading/empty/error with Retry), section (neutral, empty, danger), card grid, props, progress,
identifier, copy command, list (rows with link, media, secondary, end; column list; filter bar;
filtered empty; busy; error; `kt-more`), form (fields with hint, error, required; select; textarea;
switch; choices), menu, dialog, tooltip, toasts (buttons firing each kind), danger zone, subnav. It
uses static data and no api. The bundle is a lazy chunk, so it costs nothing on other pages.

Rejected: dev-build only (`fileReplacements` or an environment flag): one more build variant to keep
working; the page is harmless in production and useful to anyone styling a page.

### 13. Migration order and the legacy layer

Pages are migrated in parallel groups, so the old and new styles must coexist for a while:

- `_tokens.scss` keeps the old names as aliases: `--kt-bg: var(--color-surface)`,
  `--kt-surface: var(--color-surface-sunken)`, `--kt-fg: var(--color-text)`,
  `--kt-muted: var(--color-text-muted)`, `--kt-accent: var(--color-primary)`,
  `--kt-on-accent: var(--color-text-inverse)`, `--kt-danger: var(--color-danger)`,
  `--kt-ok: var(--tone-ok)`, `--kt-border: var(--color-border-strong)`, `--kt-space-N` → the
  matching `--space-N`, `--kt-radius: var(--radius-m)`, `--kt-font`/`--kt-mono` → the new stacks.
  Old pages therefore pick up the new colours and fonts on day one.
- `_layout.scss` classes and `_forms.scss` button styles stay until the last group, re-pointed at
  the new tokens; native `button` styling looks like a neutral `ktAction` so unmigrated buttons do
  not clash.
- The last group deletes the aliases, the unused legacy classes, admin's `table.dense`,
  `kt-confirm-dialog`, www's `ui/status-badge.ts` and `ui/relative-time.ts`, the old headers and
  footer, and any page SCSS left empty, after `grep` shows no user.

### 14. Page-by-page mapping

| Page | Becomes |
|---|---|
| www `home` (signed out) | public layout; `kt-page` heading "Learn to code with an AI pair, one kata at a time" style hero (instance name as heading, lede), primary "Browse katas", neutral "Sign in" / primary "Sign up"; a `.kit-cards` row: "Take a kata", "Write a kata", "Use the CLI" (with `kt-copy-command` of the instance's `cliInstall` when set) |
| `signin`, `signup`, `verify-email`, `reset-password` | auth layout; one `kt-section` with the form (`kt-field`s), full-width primary submit, OIDC providers as neutral buttons with the `key` icon above an "or" divider, `kt-error-alert` inline as today |
| `katas` | `kt-page` "Katas" + lede "Search the catalogue"; `kt-list` with `kt-filter-bar`: `kt-search-input` (q), selects difficulty and max minutes (15/30/60/120), text inputs language/tool/topic/owner (compact), `ktToggle` "Not passed yet" (signed in only); URL state as today; rows: `[media]` kata icon, title, `[secondary]` summary, a third muted line "alice · go · intermediate", `[end]` minutes `.kit-num` "30 min"; the semantic notice as an info `kt-badge`/line in the band ("Results match words only") |
| `katas/:owner/:name` | `kt-page` heading = title, lede = summary, crumbs Katas / owner, `[badges]` Draft, `[meta]` badges for languages, topics, difficulty, minutes, licence, `[actions]` version `select` + primary "Start attempt" (busy while starting); sections "Instructions" (`.prose`), "Teacher instructions" (collapsible `<details>` in a section), "Objectives" (`kt-list` rows with checks as secondary), "Your attempts", "Attempts" counts as `kt-props`, "Suggested persona" info section, "Clone" with `kt-copy-command`; signed out: a section "Sign in to read the instructions" with primary "Sign in" |
| `katas/mine` (new) | Decision 11 |
| `dashboard` | `kt-page` "Welcome back, @bob"; sections "Open attempts" (rows with status, progress), "Completed attempts", "My katas" (rows with counts and Draft badge), "Workspaces" (rows with Outdated badge); empty ones `empty` with a next-step link; actions "All attempts", "All my katas", "New workspace" |
| `attempts` (new) | Decision 11 |
| `attempts/:id` | `kt-page` heading = kata title, lede "Attempt by @bob · started 3 days ago", crumbs Attempts / name, `[badges]` status; `kt-props` (version, progress with `kt-progress`, started, last activity, submissions); section "Continue" (learner only) with `kt-copy-command`s; section "Objectives" (`kt-list`, met = solid `ok` in tone-ok, unmet = `alert` tone-bad, unreviewed = `circle` muted); one section per submission ("Submission 2 · abc1234" with `kt-identifier` commit) with its reviews as rows (reviewer, kind, trust `kt-badge`, verdict badge, per-objective results, plain-text summary); the review form inside its submission's section with `kt-field`s and `.kit-choices` |
| `workspaces` | `kt-page` "Workspaces" + primary "New workspace" in `[actions]`; `kt-list` rows: name, `[secondary]` persona · agent, `[end]` Outdated warn badge and generated relative time |
| `workspaces/new` | `kt-page` "New workspace", crumbs Workspaces; one section form: name `kt-field`, persona and agent as `.kit-choices` (title + summary), primary "Create workspace" bottom right |
| `workspaces/:id` | `kt-page` heading name, crumbs Workspaces, `[badges]` Outdated; `kt-props` persona, agent, generated, commit (`mono`); section "Next steps" (numbered, each with `kt-copy-command`); section "Regenerate" with the optional persona/agent change and a busy primary button, outcome as toast (`changed`) or info line ("already up to date") |
| `account` (+ children) | `kt-page` "Account" + `kt-subnav`; profile: section form (handle warning as info line, display name, visibility `.kit-choices` incl. "Instance default (signed in)"), success toast "Profile saved"; security: sections "Email", "Password", "Sign-in methods" (`kt-list` rows with provider and `kt-confirm` "Unlink"); tokens: `kt-list` (name, scopes badges, created/last used/expires, `kt-confirm` "Delete") + primary "New token" opening `kt-dialog`; new value shown once in an ok-toned section with `kt-identifier copy`; applications: `kt-list` with `kt-confirm` "Disconnect" |
| `/:handle` profile | `kt-page` with `[media]` an avatar circle (initial letter), heading `@alice`, lede display name, `[meta]` "Joined …"; section "Katas" (`kt-list`) |
| `not-found` (both apps) | `kt-page` "Page not found", lede, actions "Home" and (www) "Browse katas" |
| admin `users` | `kt-page` "Users" + primary "Invite user" (disabled with reason when password sign-in is off); `kt-list` cols handle / name / email / role / status `kt-badge` / joined, filter bar (search, status select), `kt-more` |
| admin `users/:id` | `kt-page` heading `@carol`, lede display name, crumbs Users, `[badges]` status, `[actions]` "Public profile" external link; `kt-props`; section "Sign-in methods"; section "Role" (select + Save); pending: section "Approval" with primary "Approve" and `kt-confirm` "Reject" ("Reject and delete account"); `kt-danger-zone` with op "Disable account" / "Enable account" |
| admin `users/new` | `kt-page` "Invite user", one form section (handle, email, role), primary "Send invitation" |
| admin `approvals` | `kt-page` "Approvals" + lede; `kt-list` rows: handle, email + provider, requested relative; `[end]` primary "Approve", `kt-confirm` "Reject" |
| admin `settings` | sections "Instance" (name, legal links), "Sign-in" (`.kit-switch` password, self-signup), "Profiles" (default visibility `.kit-choices`), Save bottom right; section "Search index" with "Rebuild index" busy button and the outcome line |
| admin `oidc` | `kt-page` "OIDC providers" + lede "Configured through the environment"; `kt-list` rows: name, `[secondary]` issuer, `[end]` provisioning badge; per provider `kt-props` (id, client id, mode meaning) and `kt-copy-command` redirect URI |
| admin `personas` / `agents` | `kt-page`; `kt-list` rows: title, `[secondary]` summary, `[end]` `kt-identifier` reference; "Not indexed yet" warn badge rows; section "New repository" (name field + primary "Create") showing the clone URL after creation |
| admin `repositories` | `kt-list` cols owner / name / kind badge / visibility / created, filter bar (kind select, owner, name search), `kt-more`; the "workspaces are not listed" note as the list's lede |
| admin `forbidden`, `not-configured` | auth layout section; forbidden: "Sign out" primary; not-configured: the two variables as `kt-identifier`s |

### 15. Dependencies and installation

`frontend/package.json` gains `@angular/cdk` `~22.3.0`, `lucide` `1.70.0`,
`@fontsource-variable/roboto-condensed` `5.3.0`, `@fontsource-variable/jetbrains-mono` `5.3.0`. Install inside
the `ui` image so `package-lock.json` and `development/data/ui/node_modules` match:

```sh
D=$PWD/development/data/ui
docker run --rm -u $(id -u):$(id -g) -v $PWD/frontend:/app -v $D/node_modules:/app/node_modules \
  -v $D/npm-cache:/cache/npm -e npm_config_cache=/cache/npm -e HOME=/tmp -w /app \
  node:24-bookworm-slim npm install --no-audit --no-fund --save-exact lucide@1.70.0 …
```

Then `development/dev up` restarts `ui` and `admin-ui` (the `ui` command reinstalls only when the
lockfile is newer than `node_modules/.package-lock.json`, which it now is not).

Budgets (`angular.json`): unchanged initial (500 kB warning / 1 MB error). `anyComponentStyle`
warning rises from 4 kB to 6 kB (the shell's grid, drawer and nav styles are one component); error
stays 8 kB. Settled in wave 3: with the shell the www initial bundle reached 520 kB. Two fixes brought it to
463 kB (admin 452 kB): the user menu (CDK menu) is rendered in `@defer (on idle)` with a same-size
placeholder showing `@handle`; and `markdown.ts` is no longer re-exported from the
`@katalog/shared` barrel but imported as `@katalog/shared/markdown` (a second `paths` entry in
`frontend/tsconfig.json`), because the `marked` package has module-level side effects, so any
import of the barrel kept its 67 kB in the initial bundle of both apps.

Settled in group 14: the page groups pushed www back to 526 kB. The real cause was that tree
shaking never worked on `@katalog/shared`: compiled Angular components keep static fields
(`static ɵcmp = …`), so the bundler treats every module behind the barrel as having side effects,
and every kit component, with CDK menu, dialog and overlay, landed in `main`. One file fixes it:
`frontend/projects/shared/package.json` with `{"name": "@katalog/shared", "private": true,
"sideEffects": false}`. Initial bundles are now 412 kB (www) and 401 kB (admin). The rule that
follows: no module in `shared/src` may rely on a top-level side effect.

## Charts, later

Not built now; recorded so a later change can follow the reference's approach:

- `chart.js` 4, tree-shaken (register only the bar, line and pie controllers and elements, category,
  linear and time scales, tooltip, legend) plus `chartjs-adapter-date-fns` and `date-fns` for time
  axes.
- Lazy: registration in a `chart.setup.ts` reached only by dynamic `import()` behind an injection
  token `CHART_LOADER: () => Promise<{ createChart(canvas, config) }>`; tests provide a fake loader.
- A pure `buildChartConfig(spec, theme, format)` (chart.js types only) that is cheap to unit-test.
- Colours from tokens at runtime: `getComputedStyle(document.documentElement)` for
  `--chart-series-1..8`, `--tone-*`, text and grid colours; re-read on `Theme` changes (the
  reference reads once, a known flaw). Categorical palette, validated for colour-vision deficiency,
  in order: `#2a78d6`, `#eb6834`, `#1baf7a`, `#eda100`, `#e87ba4`, `#008300`, `#6250d6`, `#e34948`.
- Stable colours: a series' slot from an FNV-1a hash of its id, so a kata keeps its colour on every
  chart.
- `<kt-chart type summary [labels] [series] …>`: canvas `role="img"` named by `summary`, a "Show as
  table" toggle rendering the same data as a table, `kt-state` empty when there is nothing to draw.

Candidates: an author's attempts over time per kata, pass rates on `/katas/mine`, sign-ups in admin.

## Settled during implementation

- Group 1: contrast fixes (strong border, amber) and lucide's canonical names, see "Colour tokens"
  and Decision 3. `Theme.following()` returns the next choice without switching (for the theme
  button's "Switch to Light." text).
- Group 2: `kt-menu` has no built-in chevron (callers put one in the trigger; `kt-user-menu` does);
  the footer renders only when the instance reports a legal link.
- Group 3: `kt-section` puts `role="region"` + `aria-labelledby` on its host instead of an inner
  `<section>`; `kt-state` offers Retry unless `retryable` is false; `Action` carries its own
  tooltip, so `[ktTooltip]` must not be added to a `ktAction`; `.kit-cards` ships with `kt-card`.
- Group 4: `kt-dialog` focuses the first field by selector (CDK's `first-tabbable` needs layout,
  which jsdom lacks) and has no × button (Escape, backdrop or the page's Cancel close it); `cols`
  rows reserve the chevron's space so columns align with and without a link; `kt-danger-zone`
  moves focus to "Lock" when it unlocks and back to the input when it locks.
- Wave 3: the bundle fix of Decision 15 (`@defer` user menu, `@katalog/shared/markdown`).
- Wave 4 (pages):
  - The api returns versions with their `v` prefix (`v1.0.0`); pages show them as they come (the
    old dashboard printed `vv1.0.0`).
  - Kata page crumbs are "Katas / alice / go-worker-pool" (the last crumb is the current page, so
    the owner keeps its link); an "About" section keeps the publication date, commit,
    prerequisites and authors the old page showed; the catalogue has no Search button, the search
    box commits on Enter or after 300 ms; start errors use the shared message for each code.
  - Attempt page: a "Kata page" action in the head (the heading is the kata title and `kt-props`
    values are text); the progress bar sits in the head's `[meta]`; review results and summaries
    are in the row body, not the one-line secondary slot; trust and verdict labels capitalised.
  - Account: `AccountPage` owns the only h1 ("Account") and the `kt-subnav`; the four child pages
    render sections only. The new token is shown in a section with an ok "Created" badge (sections
    have no ok tone). Disabled Save buttons use `disabledReason`.
  - Admin: the self-demotion dialog became an inline `kt-confirm` "Remove my admin role"; the users
    list drops the sign-in column (methods are on the user page); OIDC providers are one section
    each rather than list rows.
  - Not-found: each app's route component is `kt-not-found-page` around the shared
    `kt-not-found` (one selector each, no clash).
- Group 14:
  - `kt-notice` (`kit/core/notice.ts`, tone info/ok/warn/bad, icon, `role="status"` or `alert`
    for bad) is the one style for inline messages; `kt-error-alert` renders a bad `kt-notice`.
    Used for settings outcomes, "Invitations are off", the not-configured page, the catalogue's
    "words only" line and the workspace's outdated / up-to-date lines.
  - `VISIBILITY_LABEL` joins the status maps in `shared/src/statuses.ts` (admin showed raw
    `signed_in`); the private label reads "Owner and admins only" in both apps.
  - `routeLayout()` (deepest route's `data.layout`) lives in `kit/shell/shell.ts`, used by both
    app roots.
  - `Tooltip` keeps its text in a `linkedSignal` with `setText()`; `Action` uses it as a host
    directive.
  - Admin lists: only a failed fresh load puts `kt-list` into its error state; failed approve,
    reject or "Load more" show a `kt-error-alert` above the rows, which stay.
  - Removed: `kt-confirm-dialog`, www `ui/status-badge.ts` and `ui/relative-time.ts`, admin
    `table.dense`, the `--kt-*` aliases, `_layout.scss` and the legacy `_forms.scss` rules; both
    apps' `styles.scss` are three `@use` lines.

## Risks / Trade-offs

- **Many pages change at once** → each page group keeps its api logic and specs; specs are updated
  only where markup changed (selectors, texts); the legacy layer keeps unmigrated pages presentable
  while groups run in parallel.
- **jsdom and CDK overlays** → menus and dialogs render into the overlay container on
  `document.body`; specs query `document` instead of the fixture for overlay content. `kt-dialog`
  uses CDK Dialog, which works in jsdom (native `showModal` does not without a stub).
- **Bundle growth** → the shell imports the CDK menu and overlay eagerly; measured by the production
  budget in `ui-check`; `@defer` for the user menu is the fallback.
- **No browser in the loop** → the implementation cannot be looked at by its authors; `/_kit` and a
  click-through list in the report let the owner review quickly, and contrast values are computed,
  not eyeballed.
- **Inline confirmation is easier to trigger than a modal** → the confirm button appears only after
  the first click and ignores clicks during its first 400 ms, so a double click does not confirm;
  it reverts after 8 s. Whole-entity operations sit behind the locked danger zone.

## Migration Plan

Frontend only, no data. Deploy is a rebuild of both apps. Rollback is reverting the change; stored
theme choices (`katalog.theme`) keep their values.

## Open Questions

- Logo and favicon: the brand mark is the `kata` icon in a primary square for now; the owner may
  want a real logo.
- Whether `/_kit` should be hidden in production later (it reveals nothing private).
