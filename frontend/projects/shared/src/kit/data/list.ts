import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, ElementRef, OnDestroy, ViewEncapsulation, afterNextRender, inject, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action } from '../core/action';
import { type IllustrationName } from '../core/illustration';
import { State } from '../core/state';
import { Icon } from '../icon';

export type ListState = 'loading' | 'error' | 'ready';

/**
 * <kt-list label="Users" [state] [error] [busy] [count] [filtered] (retry) (clear)>: the frame of
 * every list. Slots: [band] (filter bar), [head] (column head), default (the li[ktRow]s, projected
 * into the <ul>), [empty] (empty text; `illustration` adds a line drawing above it and above the no-match text), [foot] (pager; hidden while there are no rows). Multi-column rows: style="--cols: …" on the
 * list and class="cols" on the rows; [head] uses the same template; data-label on a cell labels it once
 * the row collapses to one column.
 * Unencapsulated so it can lay out the projected [head]; every rule is scoped under kt-list.
 * A removed row that held focus (deleted from inside it) hands focus on: to the next row, else the
 * previous one, else the enclosing section's heading, else the list.
 */
@Component({
  selector: 'kt-list',
  imports: [Action, State],
  changeDetection: ChangeDetectionStrategy.OnPush,
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="kt-list-band"><ng-content select="[band]" /></div>
    @if (busy() && state() === 'ready') { <div class="kt-list-busy kit-reveal" aria-hidden="true"></div> }
    @switch (state()) {
      @case ('loading') { <kt-state class="kt-list-pad" kind="loading" /> }
      @case ('error') { <kt-state class="kt-list-pad" kind="error" [error]="error()" (retry)="retry.emit()" /> }
    }
    @if (empty()) {
      <kt-state class="kt-list-pad kt-list-empty" kind="empty" [illustration]="illustration()">
        @if (filtered()) {
          {{ noMatchText() }} <button ktAction kind="text" type="button" (click)="clear.emit()">Clear filters</button>
        } @else {
          <ng-content select="[empty]">{{ emptyText() }}</ng-content>
        }
      </kt-state>
    }
    <div class="kt-list-head" [hidden]="!rows()"><ng-content select="[head]" /></div>
    <ul [attr.aria-label]="label()" [attr.aria-busy]="busy() ? 'true' : null" [hidden]="!rows()"><ng-content /></ul>
    <div class="kt-list-foot" [hidden]="!rows()"><ng-content select="[foot]" /></div>
  `,
  styles: `
    kt-list {
      position: relative;
      display: block;
      container-type: inline-size;
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-section);
      overflow: hidden;
    }
    kt-section kt-list { margin-inline: calc(-1 * var(--kit-bleed)); border-inline: 0; border-radius: 0; box-shadow: none; }
    /* A list that ends its section closes the card: it runs to the card's bottom edge, no strip of padding below its footer. */
    kt-section > kt-list:last-child { margin-bottom: calc(-1 * var(--kit-bleed)); border-bottom: 0; border-radius: 0 0 var(--radius-m) var(--radius-m); }
    kt-list [hidden], kt-list > div:empty { display: none !important; }
    .kt-list-band { padding: var(--space-2) var(--space-4); background: var(--color-band-bg); border-bottom: 1px solid var(--color-border); }
    .kt-list-busy { position: absolute; inset: 0 0 auto; height: 2px; background: var(--color-primary); z-index: 1; }
    .kt-list-pad { display: block; padding: var(--space-4); }
    .kt-list-empty { color: var(--color-text-muted); }
    .kt-list-head > * {
      display: grid;
      grid-template-columns: var(--cols, 1fr);
      gap: var(--space-3);
      padding: var(--space-2) calc(var(--space-4) + 1.5rem) var(--space-2) var(--space-4);
      background: var(--color-surface-sunken);
      border-bottom: 1px solid var(--color-border);
      color: var(--color-text-muted);
      font-size: var(--font-size-s);
      font-weight: 600;
    }
    kt-list > ul { margin: 0; padding: 0; list-style: none; }
    kt-list > ul > li + li { border-top: 1px solid var(--color-border); }
    .kt-list-foot { padding: var(--space-2) var(--space-4); border-top: 1px solid var(--color-border); }
    @container (max-width: 48rem) {
      .kt-list-head { display: none; }
      /* Multi-column rows are one column now and the head is gone: cells with data-label="Email" say what they are. */
      kt-list li.cols [data-label]::before { content: attr(data-label) ': '; color: var(--color-text-muted); font-size: var(--font-size-s); }
    }
  `,
  host: { '[attr.aria-busy]': 'state() === "loading" ? "true" : null', '(focusin)': 'focused = $any($event.target)' },
})
export class List implements OnDestroy {
  readonly label = input<string>();
  readonly state = input<ListState>('ready');
  readonly error = input<unknown>();
  readonly busy = input(false);
  /** Number of rows; 0 with state ready shows the empty text. Leave unset to never show it. */
  readonly count = input<number | null>();
  readonly emptyText = input('Nothing here yet.');
  /** Filters are active: the empty text becomes `noMatchText` with "Clear filters". */
  readonly filtered = input(false);
  readonly noMatchText = input('No matches.');
  /** A line drawing for the empty and no-match states (line-art-illustrations design.md Decision 4). */
  readonly illustration = input<IllustrationName | null>(null);
  readonly retry = output<void>();
  readonly clear = output<void>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  protected focused: Element | null = null;
  private observer: MutationObserver | undefined;

  constructor() {
    afterNextRender(() => {
      const ul = this.host.querySelector(':scope > ul');
      if (!ul || typeof MutationObserver === 'undefined') return;
      this.observer = new MutationObserver((records) => this.removed(ul, records));
      this.observer.observe(ul, { childList: true });
    });
  }

  ngOnDestroy(): void {
    this.observer?.disconnect();
  }

  private removed(ul: Element, records: MutationRecord[]): void {
    const lost = this.focused;
    if (!lost || lost.isConnected || (document.activeElement && document.activeElement !== document.body)) return;
    for (const r of records) {
      const gone = [...r.removedNodes].some((n) => n === lost || n.contains(lost));
      if (!gone) continue;
      const next = r.nextSibling instanceof HTMLElement ? r.nextSibling : null;
      const rows = [...ul.children] as HTMLElement[];
      const row = next && rows.includes(next) ? next : rows.at(-1);
      const target =
        row?.querySelector<HTMLElement>('a[href], button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])') ??
        this.host.closest('kt-section')?.querySelector<HTMLElement>('h1, h2, h3') ??
        this.host;
      if (!target.matches('a[href], button, input, [tabindex]')) target.setAttribute('tabindex', '-1');
      target.focus();
      return;
    }
  }

  protected empty(): boolean {
    return this.state() === 'ready' && this.count() === 0;
  }
  protected rows(): boolean {
    return this.state() === 'ready' && this.count() !== 0;
  }
}

/**
 * <li ktRow [link]="['/users', u.id]">: one row. Slots [media], default (title line), [secondary],
 * [end]. With `link` the content is one anchor with a trailing chevron. class="cols" turns the
 * content into the list's --cols grid (each projected child is a column).
 */
@Component({
  selector: 'li[ktRow]',
  imports: [Icon, NgTemplateOutlet, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ng-template #content>
      <div class="media"><ng-content select="[media]" /></div>
      <div class="text">
        <div class="title"><ng-content /></div>
        <div class="secondary"><ng-content select="[secondary]" /></div>
      </div>
      <div class="end"><ng-content select="[end]" /></div>
    </ng-template>
    @if (link(); as l) {
      <a class="body" [routerLink]="l" [queryParams]="queryParams()">
        <ng-container [ngTemplateOutlet]="content" />
        <kt-icon class="chevron" name="chevron-right" />
      </a>
    } @else {
      <div class="body"><ng-container [ngTemplateOutlet]="content" /></div>
    }
  `,
  styles: `
    :host { display: block; }
    .body {
      position: relative;
      display: flex;
      align-items: center;
      gap: var(--space-3);
      min-height: var(--row-min-height);
      padding: var(--space-2) var(--space-4);
      color: inherit;
      text-decoration: none;
    }
    a.body:hover { background: var(--color-surface-hover); }
    a.body:focus-visible { outline: 2px solid var(--color-primary); outline-offset: -2px; }
    .media { flex: none; display: flex; align-items: center; justify-content: center; min-width: 2.5rem; }
    .text { flex: 1; min-width: 0; }
    .title { font-weight: 500; overflow-wrap: anywhere; }
    .secondary { overflow: hidden; color: var(--color-text-muted); font-size: var(--font-size-s); text-overflow: ellipsis; white-space: nowrap; }
    /* An ellipsis must not hide links: secondary text with links wraps instead. */
    .secondary:has(a) { white-space: normal; }
    .end { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); }
    /* A wrapper projected as [end] (badges + a button in one span) spaces its children like the slot does. */
    .end > ::ng-deep :is(span, div)[end] { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--space-2); }
    .media:empty, .secondary:empty, .end:empty { display: none; }
    .chevron { flex: none; color: var(--color-text-muted); }
    :host(.cols) .body {
      display: grid;
      grid-template-columns: var(--cols, 1fr);
      padding-right: calc(var(--space-4) + 1.5rem);
    }
    :host(.cols) .text, :host(.cols) .title { display: contents; font-weight: inherit; }
    :host(.cols) .chevron { position: absolute; right: var(--space-4); top: 50%; translate: 0 -50%; }
    @container (max-width: 48rem) { :host(.cols) .body { grid-template-columns: 1fr; gap: var(--space-1); } }
    /* Narrow list (phones): the [end] slot moves below the text, so the title keeps the full width. */
    @container (max-width: 36rem) {
      :host(:not(.cols)) .body { flex-wrap: wrap; row-gap: var(--space-1); }
      :host(:not(.cols)) .text { flex: 1 1 0; }
      :host(:not(.cols)) .end { flex: 1 0 100%; justify-content: flex-start; min-width: 0; }
      :host(:not(.cols)) .media:not(:empty) ~ .end { flex-basis: calc(100% - 2.5rem - var(--space-3)); margin-left: calc(2.5rem + var(--space-3)); }
      :host(:not(.cols)) a.body { padding-right: calc(var(--space-4) + 1.5rem); }
      :host(:not(.cols)) .chevron { position: absolute; right: var(--space-4); top: 50%; translate: 0 -50%; }
    }
  `,
})
export class Row {
  readonly link = input<string | readonly unknown[] | null>();
  readonly queryParams = input<Record<string, unknown> | null>();
}
