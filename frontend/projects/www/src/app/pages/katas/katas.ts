import { ViewportScroller } from '@angular/common';
import { Component, Injector, afterNextRender, inject, input, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ReactiveFormsModule } from '@angular/forms';
import { Router, Scroll } from '@angular/router';
import {
  ApiClient,
  Combobox,
  Events,
  FilterBar,
  List,
  Notice,
  PagedList,
  Pager,
  SearchInput,
  Segmented,
  type SegmentedOption,
  Session,
  Toggle,
  type QueryParams,
  type SearchResponse,
  type SearchResult,
  type SearchSort,
} from '@katalog/shared';
import { KataRow } from '../../lists/kata-row';
import { ListFilters } from '../../lists/list-filters';

/** Search parameters kept in the URL (design.md Decision 8), in form order. */
const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes', 'owner'] as const;
/** The search's largest offset: no page beyond it (numbered-paging design.md Decision 8). */
const MAX_OFFSET = 500;
const LIVE_EVENTS = ['kata.version.published', 'attempt.updated', 'attempt.deleted', 'review.posted'];

/**
 * `/katas`, the All tab: the URL query is the search state; the form only navigates. `sort` is the
 * browse order, `page` and `size` the page shown (numbered-paging design.md Decisions 4, 8).
 */
@Component({
  selector: 'kt-katas-page',
  imports: [ReactiveFormsModule, Combobox, FilterBar, KataRow, List, Notice, Pager, SearchInput, Segmented, Toggle],
  templateUrl: './katas.html',
  styles: `
    /* The search box gets a row of its own, above the filters, so the placeholder shows in full. */
    kt-search-input { flex: 1 1 100%; }
    .semantic-off { margin-top: var(--space-2); }
  `,
})
export class KatasPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly scroller = inject(ViewportScroller);
  private readonly injector = inject(Injector);
  protected readonly session = inject(Session);

  readonly q = input<string>();
  readonly language = input<string>();
  readonly tool = input<string>();
  readonly topic = input<string>();
  readonly difficulty = input<string>();
  readonly maxMinutes = input<string>();
  readonly owner = input<string>();
  readonly forMe = input<string>();
  readonly sort = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  protected readonly filters = new ListFilters({
    path: () => '/katas',
    form: textKeys,
    inputs: {
      q: this.q, language: this.language, tool: this.tool, topic: this.topic, difficulty: this.difficulty,
      maxMinutes: this.maxMinutes, owner: this.owner, forMe: this.forMe,
    },
    sort: this.sort,
    orders: [
      { value: 'newest', label: 'Newest' },
      { value: 'title', label: 'Title' },
      { value: 'popular', label: 'Popular' },
      { value: 'stars', label: 'Most starred' },
    ] satisfies SegmentedOption<SearchSort>[],
    // `forMe` only when signed in, and only as true.
    request: ({ forMe, ...p }) => (forMe === 'true' && this.session.me() ? { ...p, forMe } : p),
    facets: { endpoint: '/api/v1/search/katas/facets', q: false },
  });
  protected readonly form = this.filters.form;
  protected readonly order = this.filters.order;
  protected readonly active = this.filters.active;

  /** Any loaded page reported semantic search unavailable. */
  protected readonly unavailable = signal(false);
  protected readonly list = new PagedList<SearchResult>({
    id: 'katas',
    page: this.page,
    size: this.size,
    watch: () => [this.filters.apiParams(), this.order()],
    maxOffset: MAX_OFFSET,
    fetch: async (offset, limit) => {
      const res = await this.search(this.filters.apiParams(), this.order(), offset, limit);
      this.unavailable.set(res.semantic === 'unavailable');
      return { rows: res.results, total: res.total };
    },
    url: () => ({ commands: ['/katas'], queryParams: this.filters.query() }),
    loaded: () => this.applyScroll(),
  });

  /** Scroll position to restore on back navigation, once the restored rows have rendered. */
  private restoreTo: [number, number] | null = null;

  constructor() {
    // Decision 10: events reach only the users concerned; refetch when one names a shown kata.
    inject(Events).on(LIVE_EVENTS, (e) => this.list.rows().some((r) => `${r.kata.owner}/${r.kata.name}` === e.kata), () => this.list.refresh());
    // The router restores the position before the rows arrive, when the page is still short.
    this.router.events.pipe(takeUntilDestroyed()).subscribe((e) => {
      if (!(e instanceof Scroll) || !e.position) return;
      this.restoreTo = e.position;
      this.applyScroll();
    });
  }

  private applyScroll(): void {
    const pos = this.restoreTo;
    if (!pos || this.list.loading()) return;
    this.restoreTo = null;
    afterNextRender(() => this.scroller.scrollToPosition(pos), { injector: this.injector });
  }

  private search(p: QueryParams, order: SearchSort, offset: number, limit: number): Promise<SearchResponse> {
    const query: QueryParams = { ...p, limit };
    if (offset) query['offset'] = offset;
    if (!p['q'] && order !== 'newest') query['sort'] = order; // with text the order is relevance
    return this.api.get<SearchResponse>('/api/v1/search/katas', query);
  }

  protected retry(): void {
    void this.list.reload();
  }
}
