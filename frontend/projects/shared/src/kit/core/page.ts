import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { RouterLink } from '@angular/router';

export interface Crumb {
  label: string;
  link?: string | readonly unknown[];
}

/**
 * <kt-page heading="alice/worker-pool" lede="…" [crumbs]="…">: the page head (crumbs row, title with
 * [media] and [badges], [actions] right, lede row, [meta]) and the body (default slot, a column of
 * sections). The crumbs and lede rows keep their height when empty, so nothing jumps.
 */
@Component({
  selector: 'kt-page',
  imports: [RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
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
          <p class="lede" [class.placeholder]="!lede()">{{ lede() || ledePlaceholder() }}</p>
          <ng-content select="[meta]" />
        </div>
        <div class="actions"><ng-content select="[actions]" /></div>
      </div>
    </header>
    <div class="body"><ng-content /></div>
  `,
  styles: `
    :host { display: block; }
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
    @media (max-width: 40rem) {
      .main { flex-wrap: wrap; }
      .actions { justify-content: flex-start; width: 100%; }
    }
  `,
})
export class Page {
  readonly heading = input.required<string>();
  readonly lede = input<string | null | undefined>('');
  readonly ledePlaceholder = input('');
  readonly crumbs = input<readonly Crumb[]>([]);
}
