import { computed, effect, inject, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';
import type { ListState } from './kit/data/list';
import { DEFAULT_PAGE_SIZE, PAGE_SIZES } from './kit/data/pager';

/** One answer of a fetcher: the page's rows and the total of the whole list. */
export interface PageOf<T> {
  rows: T[];
  total: number;
}

export interface PagedListOptions<T> {
  /** The list's name for the remembered page size: `katalog.pageSize.<id>` in localStorage. */
  id: string;
  /** The router-bound `page` and `size` query inputs. */
  page: () => string | undefined;
  size: () => string | undefined;
  /** Read inside the loading effect: the filters, order and anything else that selects the rows. */
  watch?: () => unknown;
  fetch: (offset: number, limit: number) => Promise<PageOf<T>>;
  /** The list's address without `page` and `size`; page and size changes navigate there. */
  url: () => { commands: unknown[]; queryParams: Record<string, unknown> };
  /** The api's largest offset (the search's 500): no page beyond it is offered. */
  maxOffset?: number;
  /** After each non-quiet load has settled (the catalogue restores its scroll position). */
  loaded?: () => void;
}

/** The URL's `page`: a whole number from 1, else 1. */
export function parsePage(raw: unknown): number {
  const v = typeof raw === 'string' && /^\d+$/.test(raw) ? Number(raw) : NaN;
  return v >= 1 ? v : 1;
}

/** The URL's `size`: one of 5, 10, 20, else null. */
export function parseSize(raw: unknown): number | null {
  const v = typeof raw === 'string' ? Number(raw) : typeof raw === 'number' ? raw : NaN;
  return (PAGE_SIZES as readonly number[]).includes(v) ? v : null;
}

const storageKey = (id: string) => `katalog.pageSize.${id}`;

function storedSize(id: string): number | null {
  try {
    return parseSize(localStorage.getItem(storageKey(id)));
  } catch {
    return null; // private window, blocked storage
  }
}

function storeSize(id: string, size: number): void {
  try {
    localStorage.setItem(storageKey(id), String(size));
  } catch {
    // remembered only for this visit, through the address
  }
}

/**
 * Numbered paging shared by every paged list (numbered-paging design.md Decision 6), used by composition
 * with `kt-pager`. One effect reads `watch()`, `page` and `size` and fetches that one page, so a filter change
 * (which drops `page` from the address) costs one request. Create it in an injection context (a component field).
 */
export class PagedList<T> {
  private readonly router = inject(Router);
  readonly rows = signal<T[]>([]);
  readonly total = signal(0);
  /** The page shown (or being fetched), 1-based. */
  readonly page = signal(1);
  readonly size = signal(DEFAULT_PAGE_SIZE);
  readonly pages = computed(() => Math.max(1, Math.ceil(this.total() / this.size())));
  /** The last page that can be shown: `pages`, or fewer under `maxOffset`. */
  readonly last = computed(() => {
    const max = this.o.maxOffset;
    return max === undefined ? this.pages() : Math.min(this.pages(), Math.floor(max / this.size()) + 1);
  });
  /** Entries exist beyond the last reachable page. */
  readonly capped = computed(() => this.last() < this.pages());
  readonly loading = signal(true);
  readonly error = signal<unknown>(null);
  private readonly loaded = signal(false);
  readonly state = computed<ListState>(() => (this.loaded() ? 'ready' : this.error() ? 'error' : 'loading'));
  /** Refetching over rows already on screen (another page, a filter change). */
  readonly busy = computed(() => this.loading() && this.loaded());

  private seq = 0;

  constructor(private readonly o: PagedListOptions<T>) {
    effect(() => {
      o.watch?.();
      const page = parsePage(o.page());
      const size = parseSize(o.size()) ?? DEFAULT_PAGE_SIZE; // no page-size control any more: a size chosen earlier is not reapplied
      untracked(() => void this.load(page, size));
    });
  }

  /** Navigates to `page`, adding a history entry; the effect fetches it. */
  goTo(page: number): void {
    const p = Math.min(Math.max(1, Math.floor(page)), this.last());
    void this.navigate(p, this.size(), false);
  }

  /** Remembers `size` for this list and shows its first page. */
  setSize(size: number): void {
    if (!parseSize(size)) return;
    storeSize(this.o.id, size);
    void this.navigate(1, size, false);
  }

  /** Fetches the page shown again with loading state (retry after an error). */
  reload(): Promise<void> {
    return this.load(this.page(), this.size());
  }

  /** Live refetch of the page shown: no loading state, no error on failure (Decision 7). */
  async refresh(): Promise<void> {
    // ponytail: skipped while a fetch is in flight (that fetch is fresher anyway); no queueing.
    if (this.loading() || !this.loaded()) return;
    const seq = ++this.seq;
    try {
      const r = await this.o.fetch((this.page() - 1) * this.size(), this.size());
      if (seq !== this.seq) return;
      this.apply(r);
    } catch {
      // keep the shown rows
    }
  }

  private async load(page: number, size: number): Promise<void> {
    const seq = ++this.seq; // a slower earlier answer must not overwrite a later one
    this.loading.set(true);
    this.size.set(size);
    // A page past the api's offset cap cannot be requested; ask for the last reachable one.
    const cap = this.o.maxOffset === undefined ? page : Math.floor(this.o.maxOffset / size) + 1;
    this.page.set(Math.min(page, cap));
    try {
      const r = await this.o.fetch((this.page() - 1) * size, size);
      if (seq !== this.seq) return;
      this.error.set(null);
      this.loaded.set(true);
      const asked = this.page();
      this.apply(r);
      // Capped by maxOffset (and not sent elsewhere by apply): the address names the page shown.
      if (page !== asked && this.page() === asked) void this.navigate(asked, size, true);
    } catch (e) {
      if (seq !== this.seq) return;
      this.rows.set([]);
      this.total.set(0);
      this.loaded.set(false);
      this.error.set(e);
    } finally {
      if (seq === this.seq) {
        this.loading.set(false);
        this.o.loaded?.();
      }
    }
  }

  /** Takes an answer; a page that no longer exists falls back to the last one (replacing the address). */
  private apply(r: PageOf<T>): void {
    this.total.set(r.total);
    if (this.page() > this.last() && r.total > 0) {
      this.page.set(this.last());
      void this.navigate(this.last(), this.size(), true);
      return; // the navigation's effect fetches the last page
    }
    this.rows.set(r.rows);
  }

  private navigate(page: number, size: number, replaceUrl: boolean): Promise<boolean> {
    const u = this.o.url();
    const queryParams: Record<string, unknown> = { ...u.queryParams };
    if (page > 1) queryParams['page'] = page;
    if (size !== DEFAULT_PAGE_SIZE) queryParams['size'] = size;
    return this.router.navigate(u.commands, { queryParams, replaceUrl });
  }
}
