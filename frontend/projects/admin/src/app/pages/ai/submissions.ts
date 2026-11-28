import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import {
  ApiClient,
  Badge,
  FilterBar,
  List,
  PagedList,
  Pager,
  Row,
  SearchInput,
  Time,
  Toggle,
  type AdminAiItem,
  type AdminAiItemList,
} from '@katalog/shared';
import { ITEM_STATUS, KIND_LABEL, WAIT_REASON, acknowledgedText, backParam, detailLink, itemCounts, itemSubject, usedFor } from './items';
import { onAiActivity } from './live';

/** The status filter's choices; `pending,held` is sent as two `status` parameters. */
export const STATUS_CHOICES: { value: string; label: string }[] = [
  { value: 'pending,held', label: 'Waiting or held' },
  { value: 'pending', label: 'Pending' },
  { value: 'held', label: 'Held' },
  { value: 'acknowledged', label: 'Held · acknowledged' },
  { value: 'ok', label: 'OK' },
  { value: 'advice', label: 'Advice' },
  { value: 'flagged', label: 'Flagged' },
  { value: 'needs_work', label: 'Needs work' },
  { value: 'passed', label: 'Passed' },
  { value: 'failed', label: 'Failed' },
];

/**
 * `/ai/submissions`: every kata check and platform review job (kata-checks design.md Decisions 20, 22), filters in
 * the query string, numbered pages. No bulk re-check (drop-bulk-recheck): a kata is re-checked from its detail.
 */
@Component({
  selector: 'kt-ai-submissions',
  host: { class: 'kit-stack' },
  imports: [Badge, FilterBar, List, Pager, Row, SearchInput, Time, Toggle],
  template: `
    <kt-list label="AI submissions" style="--cols: minmax(12rem, 2fr) 8rem 7rem minmax(8rem, 1fr) 7rem" [state]="list.state()" [error]="list.error()" [busy]="list.busy()"
             [count]="items().length" emptyText="No AI submissions match." [filtered]="filtered()" (retry)="list.reload()" (clear)="clear()">
      <kt-filter-bar band [active]="filtered()" (clear)="clear()">
        <kt-search-input label="Search kata, owner or learner" [(value)]="text" (committed)="navigate({ q: $event })" />
        <select aria-label="Kind" data-testid="filter-kind" [value]="kind() ?? ''" (change)="navigate({ kind: $any($event.target).value })">
          <option value="">All kinds</option>
          <option value="kata_check">Kata checks</option>
          <option value="review">Platform reviews</option>
        </select>
        <select aria-label="Status" data-testid="filter-status" [value]="status() ?? ''" (change)="navigate({ status: $any($event.target).value })">
          <option value="">All statuses</option>
          @for (c of statusChoices; track c.value) { <option [value]="c.value">{{ c.label }}</option> }
        </select>
        <button ktToggle data-testid="filter-flagged" [pressed]="flagged() === 'true'" (pressedChange)="navigate({ flagged: $event ? 'true' : '' })">Flagged only</button>
        <button ktToggle data-testid="filter-acknowledged" [pressed]="acknowledged() === 'true'" (pressedChange)="navigate({ acknowledged: $event ? 'true' : '' })">Show acknowledged</button>
        <label class="date">From <input type="date" aria-label="From" [value]="from() ?? ''" (change)="navigate({ from: $any($event.target).value })" /></label>
        <label class="date">To <input type="date" aria-label="To" [value]="to() ?? ''" (change)="navigate({ to: $any($event.target).value })" /></label>
        <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="items().length" (pageChange)="list.goTo($event)" />
      </kt-filter-bar>
      <div head><span>Subject</span><span>Kind</span><span>Status</span><span>Details</span><span>Created</span></div>
      @for (i of items(); track i.kind + i.id) {
        <li ktRow class="cols" [link]="detailLink(i)" [queryParams]="backQuery()">
          <span class="subject">{{ subject(i) }}@if (i.flagged) { <kt-badge tone="bad" icon="warn">flagged</kt-badge> }</span>
          <span data-label="Kind">{{ kindLabel[i.kind] }}</span>
          <span data-label="Status"><kt-badge [tone]="status_[i.status].tone">{{ status_[i.status].label }}</kt-badge></span>
          <span data-label="Details" class="muted">{{ counts(i) }}@if (i.waitReason) { {{ counts(i) ? ' · ' : '' }}{{ waitReason[i.waitReason] }} }
            @if (usedFor(i); as u) { <span class="note" data-testid="used-for">{{ u }}</span> }
            @if (acknowledgedText(i); as a) { <span class="note" data-testid="acknowledged">{{ a }}</span> }</span>
          <kt-time data-label="Created" [value]="i.createdAt" />
        </li>
      }
      <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="items().length"
                [busy]="list.busy()" (pageChange)="list.goTo($event)" />
    </kt-list>
  `,
  styles: `
    .muted { color: var(--color-text-muted); }
    kt-search-input { flex: 1 1 12rem; }
    .date { display: inline-flex; align-items: center; gap: var(--space-1); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .note { display: block; font-size: var(--font-size-s); }
    .subject { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); overflow-wrap: anywhere; }
  `,
})
export class AiSubmissions {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);

  readonly q = input<string>();
  readonly kind = input<string>();
  readonly status = input<string>();
  readonly flagged = input<string>();
  /** `true`: acknowledged held versions are listed too (held-acknowledge Decision 2). */
  readonly acknowledged = input<string>();
  readonly from = input<string>();
  readonly to = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  protected readonly text = signal('');
  protected readonly statusChoices = STATUS_CHOICES;
  protected readonly status_ = ITEM_STATUS;
  protected readonly kindLabel = KIND_LABEL;
  protected readonly waitReason = WAIT_REASON;
  protected readonly subject = itemSubject;
  protected readonly counts = itemCounts;
  protected readonly usedFor = usedFor;
  protected readonly acknowledgedText = acknowledgedText;
  protected readonly detailLink = detailLink;
  /** The detail's breadcrumb returns to this filtered page of the list. */
  protected readonly backQuery = computed(() => {
    const back = backParam({
      q: this.q(), kind: this.kind(), status: this.status(), flagged: this.flagged(), acknowledged: this.acknowledged(), from: this.from(), to: this.to(),
      page: this.page(), size: this.size(),
    });
    return back ? { back } : null;
  });
  protected readonly filtered = computed(() => !!(this.q() || this.kind() || this.status() || this.flagged() || this.acknowledged() || this.from() || this.to()));

  protected readonly list = new PagedList<AdminAiItem>({
    id: 'admin.ai.submissions',
    page: this.page,
    size: this.size,
    watch: () => [this.q(), this.kind(), this.status(), this.flagged(), this.acknowledged(), this.from(), this.to()],
    fetch: async (offset, limit) => {
      const r = await this.api.get<AdminAiItemList>(this.apiUrl(), { ...this.scalarFilters(), offset, limit });
      return { rows: r.items, total: r.total };
    },
    url: () => ({ commands: ['/ai/submissions'], queryParams: this.filters() }),
  });
  protected readonly items = this.list.rows;

  constructor() {
    effect(() => this.text.set(this.q() ?? ''));
    onAiActivity(() => this.list.refresh());
  }

  /** `status` is repeatable in the api (Decision 22): each chosen value as its own parameter. */
  private apiUrl(): string {
    const statuses = (this.status() ?? '').split(',').filter(Boolean);
    return statuses.length
      ? `/api/v1/admin/ai/submissions?${statuses.map((s) => `status=${encodeURIComponent(s)}`).join('&')}`
      : '/api/v1/admin/ai/submissions';
  }

  private scalarFilters(): Record<string, string> {
    const p: Record<string, string> = {};
    for (const [k, v] of [['q', this.q()], ['kind', this.kind()], ['flagged', this.flagged()], ['acknowledged', this.acknowledged()], ['from', this.from()], ['to', this.to()]] as const)
      if (v) p[k] = v;
    return p;
  }

  private filters(): Record<string, string> {
    const p = this.scalarFilters();
    if (this.status()) p['status'] = this.status()!;
    return p;
  }

  protected clear(): void {
    this.text.set('');
    this.navigate({ q: '', kind: '', status: '', flagged: '', acknowledged: '', from: '', to: '' });
  }

  /** A filter change shows the first page; the page size stays. */
  protected navigate(params: Record<string, string>): void {
    void this.router.navigate([], {
      queryParams: { ...Object.fromEntries(Object.entries(params).map(([k, v]) => [k, v || null])), page: null },
      queryParamsHandling: 'merge',
    });
  }
}
