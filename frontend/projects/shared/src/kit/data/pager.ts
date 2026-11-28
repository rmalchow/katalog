import { ChangeDetectionStrategy, Component, ElementRef, afterNextRender, booleanAttribute, computed, effect, inject, input, output, signal, Injector, untracked } from '@angular/core';
import { Icon } from '../icon';

/** The page sizes every paged list offers (numbered-paging design.md Decision 5). */
export const PAGE_SIZES = [5, 10, 20] as const;
export const DEFAULT_PAGE_SIZE = 10;

/** Positions between the arrows: previous, current, next (owner, 2026-11-28). */
export const PAGER_SLOTS = 3;

export type PagerSlot = { kind: 'page'; page: number } | { kind: 'gap' } | { kind: 'empty' };

/**
 * The three positions for `page` of `pages`: the previous page (an empty placeholder on page 1), the current
 * page (marked) and the next page (an empty placeholder on the last page). Always PAGER_SLOTS entries, so the
 * control never changes width. `gap` is no longer produced; it stays in the type for the template.
 */
export function pagerSlots(page: number, pages: number): PagerSlot[] {
  const n = Math.max(1, Math.floor(pages));
  const p = Math.min(Math.max(1, Math.floor(page)), n);
  const pg = (x: number): PagerSlot => ({ kind: 'page', page: x });
  const empty: PagerSlot = { kind: 'empty' };
  return [p > 1 ? pg(p - 1) : empty, pg(p), p < n ? pg(p + 1) : empty];
}

/**
 * <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
 * [busy]="list.busy()" (pageChange)="list.goTo($event)" />: the footer of a paged list (no page-size control since pager-in-filter-bar; `size` still comes from the URL)
 * (numbered-paging design.md). Left "Showing 11–20 of 189", right the per-page choice and the page controls
 * `[<] [9] [10] [11] [>]` in three fixed positions (previous, current, next); under 34rem of list width `[<] 10 / 19 [>]`.
 * Widths are fixed for up to three digits (Decision 2). After a page it asked for has rendered, it scrolls the
 * enclosing kt-list into view, focuses its list and announces "Page 3 of 19" (Decision 11).
 */
@Component({
  selector: 'kt-pager',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (!top()) { <span class="range">Showing {{ from() }}–{{ to() }} of {{ total() }}<ng-content /></span> }
    <span class="controls">
      <nav [attr.aria-label]="top() ? 'Pagination, top' : 'Pagination'">
        <button type="button" class="arrow" aria-label="Previous page" [disabled]="page() <= 1" (click)="go(page() - 1)">
          <kt-icon name="chevron-left" />
        </button>
        <span class="slots">
          @for (s of slots(); track $index) {
            @switch (s.kind) {
              @case ('page') {
                <button type="button" class="slot" [attr.aria-label]="'Page ' + $any(s).page" [attr.aria-current]="$any(s).page === page() ? 'page' : null"
                        (click)="go($any(s).page)">{{ $any(s).page }}</button>
              }
              @case ('gap') { <span class="slot gap" aria-hidden="true">…</span> }
              @default { <span class="slot empty" aria-hidden="true"></span> }
            }
          }
        </span>
        <span class="compact" aria-hidden="true">{{ page() }} / {{ last() }}</span>
        <button type="button" class="arrow" aria-label="Next page" [disabled]="page() >= last()" (click)="go(page() + 1)">
          <kt-icon name="chevron-right" />
        </button>
      </nav>
    </span>
    @if (!top()) { <span class="visually-hidden" aria-live="polite">{{ announced() }}</span> }
  `,
  styles: `
    :host {
      display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2) var(--space-3);
      min-height: var(--control-height); font-variant-numeric: tabular-nums;
    }
    /* "Showing 999–999 of 999" fits: the box keeps its width while the numbers change (Decision 2). */
    .range { min-inline-size: 23ch; color: var(--color-text-muted); }
    .controls { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); margin-inline-start: auto; }
    nav, .slots { display: flex; align-items: center; gap: var(--space-1); }
    button, .slot, .compact {
      box-sizing: border-box; display: inline-flex; align-items: center; justify-content: center;
      height: var(--control-height); padding: 0 var(--space-2);
      font: inherit; font-variant-numeric: tabular-nums; color: var(--color-text);
    }
    button {
      background: var(--color-surface); border: 1px solid var(--color-border-strong); border-radius: var(--radius-m); cursor: pointer;
    }
    button:hover:not(:disabled) { background: var(--color-surface-hover); }
    button:disabled { color: var(--color-text-muted); opacity: 0.5; cursor: default; }
    button:focus-visible { outline: none; border-color: var(--color-primary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    button[aria-current='page'] { color: var(--color-primary); background: var(--color-primary-selected); border-color: var(--color-primary); font-weight: 600; }
    /* Three digits wide, whatever is in it: "9", "10" and "100" have the same box; "1000" may grow. */
    .slot { min-inline-size: max(var(--control-height), calc(3ch + 2 * var(--space-2) + 2px)); }
    .arrow { min-inline-size: var(--control-height); }
    .gap { color: var(--color-text-muted); }
    .empty { visibility: hidden; }
    :host([top]) { flex-wrap: nowrap; min-height: 0; }
    .compact { display: none; min-inline-size: 7ch; padding: 0; }
    /* A narrow list (Decision 3): previous, "3 / 19", next. kt-list is the size container. */
    @container (max-width: 34rem) {
      .slots { display: none; }
      .compact { display: inline-flex; }
    }
  `,
})
export class Pager {
  /** The current page, 1-based. */
  readonly page = input(1);
  /** The last page that can be shown (the search caps it below ⌈total / size⌉). */
  readonly pages = input(1);
  readonly size = input<number>(DEFAULT_PAGE_SIZE);
  readonly total = input(0);
  /** Rows on the current page. */
  readonly shown = input(0);
  /** The page is being fetched; focus waits for the new rows. */
  readonly busy = input(false, { transform: booleanAttribute });
  /** The copy at the right end of the filter bar: only the page controls, no range text and no announcement. */
  readonly top = input(false, { transform: booleanAttribute });
  readonly pageChange = output<number>();
  readonly sizeChange = output<number>();

  protected readonly last = computed(() => Math.max(1, this.pages()));
  protected readonly slots = computed(() => pagerSlots(this.page(), this.last()));
  protected readonly from = computed(() => (this.shown() ? (this.page() - 1) * this.size() + 1 : 0));
  protected readonly to = computed(() => (this.shown() ? (this.page() - 1) * this.size() + this.shown() : 0));
  protected readonly announced = signal('');

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  /** The page this pager asked for and has not focused yet. */
  private requested: number | null = null;

  constructor() {
    effect(() => {
      const page = this.page();
      if (this.busy() || this.requested !== page) return;
      this.requested = null;
      const pages = this.last();
      untracked(() => afterNextRender(() => this.land(page, pages), { injector: this.injector }));
    });
  }

  protected go(page: number): void {
    const p = Math.min(Math.max(1, page), this.last());
    if (p === this.page()) return;
    this.requested = p;
    this.pageChange.emit(p);
  }

  protected pickSize(size: number | undefined): void {
    if (size && size !== this.size()) this.sizeChange.emit(size);
  }

  /** The new page has rendered: list top into view, focus on the list, "Page 3 of 19" announced. */
  private land(page: number, pages: number): void {
    const list = this.host.closest('kt-list') as HTMLElement | null;
    if (list) {
      list.scrollTop = 0; // the Inbox list scrolls inside its card
      list.scrollIntoView?.({ block: 'start' });
      const ul = list.querySelector<HTMLElement>(':scope > ul');
      if (ul) {
        ul.tabIndex = -1;
        ul.focus({ preventScroll: true });
      }
    }
    this.announced.set(`Page ${page} of ${pages}`);
  }
}
