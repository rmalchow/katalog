import { ChangeDetectionStrategy, Component, booleanAttribute, input } from '@angular/core';
import { RouterLink, type UrlTree } from '@angular/router';

export interface Crumb {
  label: string;
  /** A UrlTree carries query parameters (e.g. a list's filters to return to). */
  link?: string | readonly unknown[] | UrlTree;
}

/**
 * <kt-page heading="alice/worker-pool" lede="…" [crumbs]="…">: the page head (crumbs row, title with
 * [media] and [badges], [actions] right, lede row, [meta]) and the body (default slot, a column of
 * sections). The crumbs row is always there, one line high, also without crumbs, and the lede row of a page that
 * binds [lede] keeps its height when empty, so nothing jumps; a page that never sets [lede] or [ledePlaceholder]
 * has no lede row. [media] sits in a box of fixed width, so a tile and an avatar put the title at the same place.
 * [art] (a kt-illustration) stands at the band's right end, after [actions]. [tabs] (a kt-subnav) sits between head and body; [aside] comes above the body, or stands beside it when the
 * shell's `aside` layout gives room for it beyond the content column.
 *
 * Every head is a band of one geometry (page-header-band design.md Decisions 1–3): a 4px strip on top, a 1px
 * frame, the same paddings; with [tabs] head and tabs are one band, closed below the tab row, without [tabs] the
 * head closes itself. The band is neutral (a strip in the border colour, no tint); `tinted` washes it in
 * `--tech-tint` under a `--tech-hue` strip and underlines the current tab in `--tech-ink` (the kata page,
 * colour-accents design.md Decision 6), each falling back to the neutral value when the property is not set.
 */
@Component({
  selector: 'kt-page',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.tinted]': 'tinted()' },
  template: `
    <div class="frame">
    <header class="head">
      @if (crumbs().length) {
        <nav class="crumbs" aria-label="Breadcrumb">
          <ol>
            @for (c of crumbs(); track $index) {
              <li>
                @if ($last) {
                  <span aria-current="page">{{ c.label }}</span>
                } @else if (c.link) {
                  <a [routerLink]="c.link">{{ c.label }}</a>
                } @else {
                  <span>{{ c.label }}</span>
                }
              </li>
            }
          </ol>
        </nav>
      } @else {
        <div class="crumbs"></div>
      }
      <div class="main">
        <div class="media"><ng-content select="[media]" /></div>
        <div class="text">
          <div class="title">
            <h1 tabindex="-1">{{ heading() }}</h1>
            <ng-content select="[badges]" />
          </div>
          @if (lede() || ledePlaceholder()) {
            <p class="lede" [class.placeholder]="!lede()?.text">{{ lede()?.text || ledePlaceholder() }}</p>
          }
          <ng-content select="[meta]" />
        </div>
        <div class="actions"><ng-content select="[actions]" /></div>
        <div class="art"><ng-content select="[art]" /></div>
      </div>
    </header>
    <div class="tabs"><ng-content select="[tabs]" /></div>
    <div class="aside"><ng-content select="[aside]" /></div>
    <div class="body"><ng-content /></div>
    </div>
  `,
  styles: `
    /* [tabs] and [aside] (kata-settings-tab design.md Decision 5): one column, no wider than a page's regular
       content column, tabs above the body and the aside between them. Where the shell's 'aside' layout leaves room
       for the column at its full width plus the aside, the aside moves beside the body, below the tabs. */
    :host { display: block; container: kt-page / inline-size; }
    .frame { display: grid; grid-template-columns: minmax(0, 1fr); max-width: var(--page-column, var(--content-max-width)); margin-inline: auto; }
    .tabs:empty, .aside:empty { display: none; }
    .tabs { margin-bottom: var(--section-gap); }
    .aside { margin-bottom: var(--section-gap); min-width: 0; } /* narrow: above the tab's content, in the column */
    /* The column stays centred exactly where other pages have it; the aside hangs in the right margin, mirrored by
       an empty track on the left. 115rem = --content-max-width (80rem) + 2 × (--space-5 + --page-aside-width (16rem));
       a container query takes no var(). */
    @container kt-page (min-width: 115rem) {
      .frame {
        max-width: none;
        grid-template-columns: var(--page-aside-width) minmax(0, var(--page-column, var(--content-max-width))) var(--page-aside-width);
        grid-template-areas: '. head .' '. tabs .' '. body aside';
        justify-content: center;
        column-gap: var(--section-gap);
      }
      .head { grid-area: head; }
      .tabs { grid-area: tabs; }
      .body { grid-area: body; }
      .aside { grid-area: aside; align-self: start; margin-bottom: 0; }
    }
    /* The band (page-header-band design.md Decision 1): one geometry for every page, neutral unless tinted. */
    :host { --band-strip: var(--color-border); --band-wash: var(--color-surface); --subnav-accent: var(--color-primary); --subnav-border: transparent; }
    :host(.tinted) {
      --band-strip: var(--tech-hue, var(--color-border));
      --band-wash: var(--tech-tint, var(--color-surface));
      --subnav-accent: var(--tech-ink, var(--color-primary));
    }
    .head {
      margin-bottom: 0;
      padding: var(--space-5) var(--space-5) var(--space-4);
      background: linear-gradient(180deg, var(--band-wash), var(--color-surface) 92%);
      border: 1px solid var(--color-border);
      border-top: 4px solid var(--band-strip);
      border-bottom: 0;
      border-radius: var(--radius-m) var(--radius-m) 0 0;
    }
    /* Without a tab row the head closes itself (Decision 2). */
    .head:has(+ .tabs:empty) {
      margin-bottom: var(--section-gap);
      border-bottom: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-section);
    }
    /* One line, always (Decision 3): the title below never moves, whether a page has crumbs or not. */
    .crumbs { height: 1.25rem; line-height: 1.25rem; margin-bottom: var(--space-3); font-size: var(--font-size-s); color: var(--color-text-muted); }
    ol { display: flex; flex-wrap: nowrap; margin: 0; padding: 0; list-style: none; white-space: nowrap; overflow: hidden; }
    /* Long trails (page-breadcrumbs design.md Decision 12): every crumb may shrink to an ellipsis, the last one
       least, and the row clips rather than scrolling the page sideways. */
    li { flex: 0 1 auto; min-width: 3ch; overflow: hidden; text-overflow: ellipsis; }
    li:last-child { flex-shrink: 0.25; min-width: 6ch; }
    li + li::before { content: '/'; padding: 0 var(--space-2); color: var(--color-text-muted); }
    a { color: var(--color-text-muted); }
    a:hover { color: var(--color-link); }
    /* At least the media's height on every page, with media or without: a title with one line under it fits, so the
       tab row below starts at the same height (page-header-band design.md Decision 2). */
    .main { display: flex; align-items: flex-start; gap: var(--space-4); min-height: 4rem; }
    /* The widest media (the kata tile, 4rem): an avatar sits in the same box, so the title starts at the same x. */
    .media { flex: none; display: flex; width: 4rem; }
    .media:empty { display: none; }
    .text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--space-1); }
    .title { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
    h1 { margin: 0; font-size: var(--font-size-2xl); overflow-wrap: anywhere; }
    .lede { min-height: 1.375rem; margin: 0; color: var(--color-text-muted); }
    .lede.placeholder { font-style: italic; }
    .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .actions:empty { display: none; }
    /* [art]: a decorative drawing at the band's end (ai-page-cards design.md Decision 1). It never moves the title,
       and shrinks with the viewport rather than wrapping onto a row of its own. */
    .art { flex: none; align-self: center; width: clamp(5rem, 22vw, 9rem); }
    .art > ::ng-deep * { width: 100%; }
    .art:empty { display: none; }
    /* A wrapper projected as [actions] (<div actions>…</div>) lays its children out like the slot does. */
    .actions > ::ng-deep [actions] { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0; }
    .body { display: flex; flex-direction: column; gap: var(--section-gap); }
    /* The tab row keeps the column's full width (the tab's content lines up with it): its frame is drawn with inset
       shadows, which take no room, and the tabs are inset inside the subnav's own row. */
    .tabs {
      --subnav-inset: var(--space-4);
      background: var(--color-surface);
      border-radius: 0 0 var(--radius-m) var(--radius-m);
      box-shadow: inset 1px 0 var(--color-border), inset -1px 0 var(--color-border), inset 0 -1px var(--color-border), var(--shadow-section);
    }
    @media (max-width: 40rem) {
      .main { flex-wrap: wrap; }
      .actions { justify-content: flex-start; width: 100%; }
      .head { padding: var(--space-4) var(--space-4) var(--space-3); }
      .tabs { --subnav-inset: var(--space-2); }
    }
  `,
})
export class Page {
  readonly heading = input.required<string>();
  /** Wrapped by the transform, which runs only when the input is set: null means "never set", so no row. */
  readonly lede = input<{ text: string | null | undefined } | null, string | null | undefined>(null, { transform: (text) => ({ text }) });
  readonly ledePlaceholder = input('');
  readonly crumbs = input<readonly Crumb[]>([]);
  readonly tinted = input(false, { transform: booleanAttribute });
}
