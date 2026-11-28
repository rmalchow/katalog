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
 * sections). The crumbs row, and the lede row of a page that binds [lede], keep their height when empty,
 * so nothing jumps; a page that never sets [lede] or [ledePlaceholder] has no lede row. [tabs] (a kt-subnav)
 * sits between head and body; [aside] comes above the body, or stands beside it when the shell's `aside` layout
 * gives room for it beyond the content column. `tinted` draws head and tabs as one band washed in `--tech-tint`
 * under a `--tech-hue` strip, the current tab underlined in `--tech-ink` (the kata page, colour-accents design.md
 * Decision 6); without those properties the band is neutral.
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
        <ng-content select="[media]" />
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
    .tabs { margin-bottom: var(--space-5); }
    .aside { margin-bottom: var(--space-5); min-width: 0; } /* narrow: above the tab's content, in the column */
    /* The column stays centred exactly where other pages have it; the aside hangs in the right margin, mirrored by
       an empty track on the left. 115rem = --content-max-width (80rem) + 2 × (--space-5 + --page-aside-width (16rem));
       a container query takes no var(). */
    @container kt-page (min-width: 115rem) {
      .frame {
        max-width: none;
        grid-template-columns: var(--page-aside-width) minmax(0, var(--page-column, var(--content-max-width))) var(--page-aside-width);
        grid-template-areas: '. head .' '. tabs .' '. body aside';
        justify-content: center;
        column-gap: var(--space-5);
      }
      .head { grid-area: head; }
      .tabs { grid-area: tabs; }
      .body { grid-area: body; }
      .aside { grid-area: aside; align-self: start; margin-bottom: 0; }
    }
    .head { margin-bottom: var(--space-5); }
    .crumbs { min-height: 1.25rem; margin-bottom: var(--space-1); font-size: var(--font-size-s); color: var(--color-text-muted); }
    ol { display: flex; flex-wrap: wrap; margin: 0; padding: 0; list-style: none; }
    li + li::before { content: '/'; padding: 0 var(--space-2); color: var(--color-text-muted); }
    a { color: var(--color-text-muted); }
    a:hover { color: var(--color-link); }
    .main { display: flex; align-items: flex-start; gap: var(--space-4); }
    .text { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: var(--space-1); }
    .title { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
    h1 { margin: 0; font-size: var(--font-size-2xl); overflow-wrap: anywhere; }
    .lede { min-height: 1.375rem; margin: 0; color: var(--color-text-muted); }
    .lede.placeholder { font-style: italic; }
    .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
    .actions:empty { display: none; }
    /* A wrapper projected as [actions] (<div actions>…</div>) lays its children out like the slot does. */
    .actions > ::ng-deep [actions] { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0; }
    .body { display: flex; flex-direction: column; gap: var(--space-5); }
    /* Tinted: head and tabs read as one band, the tint fading into the surface above the tab row. */
    :host(.tinted) { --subnav-accent: var(--tech-ink, var(--color-primary)); --subnav-border: transparent; }
    :host(.tinted) .head {
      margin-bottom: 0;
      padding: var(--space-5) var(--space-5) var(--space-4);
      background: linear-gradient(180deg, var(--tech-tint, var(--color-surface-sunken)), var(--color-surface) 92%);
      border: 1px solid var(--color-border);
      border-top: 4px solid var(--tech-hue, var(--color-border-strong));
      border-bottom: 0;
      border-radius: var(--radius-m) var(--radius-m) 0 0;
    }
    /* The tab row keeps the column's full width (the tab's content lines up with it): its frame is drawn with inset
       shadows, which take no room, and the tabs are inset inside the subnav's own row. */
    :host(.tinted) .tabs {
      --subnav-inset: var(--space-4);
      background: var(--color-surface);
      border-radius: 0 0 var(--radius-m) var(--radius-m);
      box-shadow: inset 1px 0 var(--color-border), inset -1px 0 var(--color-border), inset 0 -1px var(--color-border), var(--shadow-section);
    }
    @media (max-width: 40rem) {
      .main { flex-wrap: wrap; }
      .actions { justify-content: flex-start; width: 100%; }
      :host(.tinted) .head { padding: var(--space-4) var(--space-4) var(--space-3); }
      :host(.tinted) .tabs { --subnav-inset: var(--space-2); }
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
