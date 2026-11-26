import { ViewportScroller } from '@angular/common';
import { Component, Injector, afterNextRender, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NonNullableFormBuilder, ReactiveFormsModule } from '@angular/forms';
import { Router, Scroll } from '@angular/router';
import {
  Action,
  ApiClient,
  Badge,
  Combobox,
  type ComboOption,
  type ComboSource,
  ErrorAlert,
  FilterBar,
  Icon,
  List,
  leadTech,
  type ListState,
  More,
  Notice,
  Page,
  Row,
  SearchInput,
  Segmented,
  type SegmentedOption,
  Session,
  TechIcon,
  Toggle,
  type FacetsResponse,
  type QueryParams,
  type SearchResponse,
  type SearchResult,
  type SearchSort,
} from '@katalog/shared';

/** Search parameters kept in the URL (design.md Decision 8), in form order. */
const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes', 'owner'] as const;
const PAGE = 20;
/** The api's `limit` maximum: restoring `n` rows fetches in chunks of this. */
const CHUNK = 50;

/**
 * `/katas`: the URL query is the search state; the form only navigates. `sort` is the browse order
 * and `n` the number of results shown (catalogue-paging design.md Decision 11).
 */
@Component({
  selector: 'kt-katas-page',
  imports: [ReactiveFormsModule, Action, Badge, Combobox, ErrorAlert, FilterBar, Icon, List, More, Notice, Page, Row, SearchInput, Segmented, TechIcon, Toggle],
  templateUrl: './katas.html',
  styles: `
    /* The search box gets a row of its own, above the filters, so the placeholder shows in full. */
    kt-search-input { flex: 1 1 100%; }
    kt-combobox { flex: 1 1 10rem; }
    /* A chosen filter sizes to its value (owner feedback: labels ate the width and truncated values). */
    kt-combobox.filled { flex: 0 1 auto; max-width: 18rem; }
    .semantic-off { margin-top: var(--space-2); }
    /* The title wraps at word breaks (up to 3 lines) instead of ellipsizing mid-word on a phone (UAT-19);
       owner and version move to a line of their own when they no longer fit beside it. */
    .head { display: flex; flex-wrap: wrap; align-items: baseline; column-gap: var(--space-2); min-width: 0; }
    .title { min-width: 0; display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 3; line-clamp: 3; overflow: hidden; overflow-wrap: break-word; }
    .by { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 400; }
    .more-error { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-2); margin-bottom: var(--space-2); }
    .more-error kt-error-alert { align-self: stretch; }
    .foot { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1); }
    .foot kt-more { flex: 1 1 auto; }
    .foot kt-more.capped { flex: none; }
  `,
})
export class KatasPage {
  protected readonly lead = leadTech;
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
  readonly n = input<string>();

  protected readonly form = inject(NonNullableFormBuilder).group({
    q: '',
    language: '',
    tool: '',
    topic: '',
    difficulty: '',
    maxMinutes: '',
    owner: '',
    forMe: false,
  });

  protected readonly orders: SegmentedOption<SearchSort>[] = [
    { value: 'newest', label: 'Newest' },
    { value: 'title', label: 'Title' },
    { value: 'popular', label: 'Popular' },
  ];

  protected readonly rows = signal<SearchResult[]>([]);
  /** The latest page's answer (total, nextOffset); null until the first load and after it failed. */
  protected readonly last = signal<SearchResponse | null>(null);
  /** Any loaded page reported semantic search unavailable. */
  protected readonly unavailable = signal(false);
  protected readonly error = signal<unknown>(null);
  protected readonly loading = signal(true);
  protected readonly loadingMore = signal(false);
  protected readonly moreError = signal<unknown>(null);

  /** The api parameters for the current URL; `forMe` only when signed in. Feeds the facets too. */
  private readonly params = computed(() => {
    const p: QueryParams = {};
    for (const k of textKeys) {
      const v = this[k]()?.trim();
      if (v) p[k] = v;
    }
    if (this.forMe() === 'true' && this.session.me()) p['forMe'] = 'true';
    return p;
  });
  /** The URL's browse order; anything else is newest. */
  protected readonly order = computed<SearchSort>(() => {
    const s = this.sort();
    return s === 'title' || s === 'popular' ? s : 'newest';
  });
  /** The URL's `n`: a multiple of 20 from 40 to 520, else the first page. */
  private readonly shown = computed(() => {
    const v = Number(this.n());
    return Number.isInteger(v) && v % PAGE === 0 && v >= 2 * PAGE && v <= 520 ? v : PAGE;
  });

  protected readonly state = computed<ListState>(() =>
    this.last() ? 'ready' : this.error() ? 'error' : 'loading');
  /** Any search parameter in the URL: the filter bar offers "Clear". */
  protected readonly active = computed(() => Object.keys(this.params()).length > 0);
  protected readonly slug = (s: string): string | null => s.trim().toLowerCase() || null;
  protected readonly ownerName = (s: string): string | null => s.trim().replace(/^@/, '') || null;
  protected readonly level = (s: string): string | null => {
    const v = s.trim().toLowerCase();
    return ['beginner', 'intermediate', 'advanced'].includes(v) ? v : null;
  };
  /** Chip text only: the URL keeps the raw value. */
  protected readonly capitalised = (v: string): string => v.charAt(0).toUpperCase() + v.slice(1);
  protected readonly atMost = (v: string): string => `≤ ${v} min`;
  protected readonly minutes = (s: string): string | null => {
    const v = s.trim();
    return /^\d+$/.test(v) && +v >= 1 && +v <= 10000 ? String(+v) : null;
  };

  protected readonly languages = this.facet('language');
  protected readonly tools = this.facet('tool');
  protected readonly topics = this.facet('topic');
  protected readonly difficulties = this.facet('difficulty');
  protected readonly owners = this.facet('owner');
  /** ponytail: fixed presets; any whole number is still accepted by `minutes`. */
  protected readonly presets: ComboSource = (term) =>
    ['15', '30', '60', '120']
      .filter((m) => m.startsWith(term.trim()))
      .map((m): ComboOption => ({ value: m, label: `≤ ${m} min` }));

  /** Suggestions for one field, in the context of the URL's other filters (not `q`, not itself, no order or paging). */
  private facet(field: 'language' | 'tool' | 'topic' | 'difficulty' | 'owner'): ComboSource {
    return async (term) => {
      const { q: _q, [field]: _own, ...context } = this.params();
      const r = await this.api.get<FacetsResponse>('/api/v1/search/katas/facets', { ...context, field, term, limit: 10 });
      return r.values.map((v) => ({ value: v.value, count: v.count }));
    };
  }

  private seq = 0;
  /** Scroll position to restore on back navigation, once the restored rows have rendered. */
  private restoreTo: [number, number] | null = null;

  constructor() {
    // Keys on the search parameters and the order only: "Load more" changing `n` must not reload.
    effect(() => {
      const p = this.params();
      const order = this.order();
      untracked(() => {
        this.form.reset({
          q: '', language: '', tool: '', topic: '', difficulty: '', maxMinutes: '', owner: '',
          ...(p as Record<string, string>),
          forMe: p['forMe'] === 'true',
        });
        void this.load(p, order, this.shown());
      });
    });
    // The router restores the position before the rows arrive, when the page is still short.
    this.router.events.pipe(takeUntilDestroyed()).subscribe((e) => {
      if (!(e instanceof Scroll) || !e.position) return;
      this.restoreTo = e.position;
      this.applyScroll();
    });
  }

  private applyScroll(): void {
    const pos = this.restoreTo;
    if (!pos || this.loading()) return;
    this.restoreTo = null;
    afterNextRender(() => this.scroller.scrollToPosition(pos), { injector: this.injector });
  }

  private page(p: QueryParams, order: SearchSort, offset: number, limit: number): Promise<SearchResponse> {
    const query: QueryParams = { ...p, limit };
    if (offset) query['offset'] = offset;
    if (!p['q'] && order !== 'newest') query['sort'] = order; // with text the order is relevance
    return this.api.get<SearchResponse>('/api/v1/search/katas', query);
  }

  /** Loads the first `count` results, sequentially in chunks of at most 50. */
  private async load(p: QueryParams, order: SearchSort, count: number): Promise<void> {
    const seq = ++this.seq;
    this.loading.set(true);
    this.loadingMore.set(false);
    this.moreError.set(null);
    try {
      const rows: SearchResult[] = [];
      let unavailable = false;
      let res: SearchResponse;
      let offset = 0;
      do {
        res = await this.page(p, order, offset, Math.min(CHUNK, count - offset));
        if (seq !== this.seq) return;
        rows.push(...fresh(rows, res.results));
        unavailable ||= res.semantic === 'unavailable';
        offset = res.nextOffset ?? count;
      } while (offset < count);
      this.rows.set(rows);
      this.last.set(res);
      this.unavailable.set(unavailable);
      this.error.set(null);
    } catch (e) {
      if (seq !== this.seq) return;
      this.rows.set([]);
      this.last.set(null);
      this.error.set(e);
    } finally {
      if (seq === this.seq) {
        this.loading.set(false);
        this.applyScroll();
      }
    }
  }

  protected async loadMore(): Promise<void> {
    const offset = this.last()?.nextOffset;
    if (offset == null || this.loadingMore()) return;
    const seq = this.seq;
    this.loadingMore.set(true);
    this.moreError.set(null);
    try {
      const res = await this.page(this.params(), this.order(), offset, PAGE);
      if (seq !== this.seq) return;
      this.rows.update((rows) => [...rows, ...fresh(rows, res.results)]);
      this.last.set(res);
      if (res.semantic === 'unavailable') this.unavailable.set(true);
      // scroll: 'manual' keeps the router from scrolling to the top on this URL change.
      void this.router.navigate(['/katas'], {
        queryParams: { ...this.query(), n: offset + PAGE },
        replaceUrl: true,
        scroll: 'manual',
      });
    } catch (e) {
      if (seq === this.seq) this.moreError.set(e);
    } finally {
      if (seq === this.seq) this.loadingMore.set(false);
    }
  }

  /** The URL's search parameters and order, without `n`. */
  private query(order = this.order()): Record<string, string> {
    const q: Record<string, string> = {};
    for (const k of textKeys) {
      const v = this[k]()?.trim();
      if (v) q[k] = v;
    }
    if (this.forMe() === 'true') q['forMe'] = 'true';
    if (order !== 'newest') q['sort'] = order;
    return q;
  }

  /** Further results exist that the api will not page to (its offset cap). */
  protected capped(l: SearchResponse): boolean {
    return l.nextOffset === null && this.rows().length < l.total;
  }

  protected retry(): void {
    void this.load(this.params(), this.order(), this.shown());
  }

  /** Clears text and filters; the order is a view choice and stays. */
  protected clear(): void {
    const order = this.order();
    void this.router.navigate(['/katas'], { queryParams: order === 'newest' ? {} : { sort: order } });
  }

  protected sortBy(order: SearchSort | undefined): void {
    void this.router.navigate(['/katas'], { queryParams: this.query(order ?? 'newest') });
  }

  protected submit(): void {
    const v = this.form.getRawValue();
    const queryParams: Record<string, string> = {};
    for (const k of textKeys) {
      const s = String(v[k] ?? '').trim(); // type=number inputs yield numbers or null
      if (s) queryParams[k] = s;
    }
    if (v.forMe && this.session.me()) queryParams['forMe'] = 'true';
    if (this.order() !== 'newest') queryParams['sort'] = this.order();
    void this.router.navigate(['/katas'], { queryParams });
  }
}

/** `next` without the katas already in `shown` (offset pages can shift between requests). */
function fresh(shown: SearchResult[], next: SearchResult[]): SearchResult[] {
  const ids = new Set(shown.map((r) => r.kata.id));
  return next.filter((r) => !ids.has(r.kata.id));
}
