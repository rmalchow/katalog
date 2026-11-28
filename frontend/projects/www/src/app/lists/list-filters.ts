import { computed, effect, inject, untracked } from '@angular/core';
import { FormControl, FormGroup } from '@angular/forms';
import { Router } from '@angular/router';
import { ApiClient, type ComboOption, type ComboSource, type FacetsResponse, type QueryParams, type SegmentedOption } from '@katalog/shared';

export type FacetField = 'language' | 'tool' | 'topic' | 'difficulty' | 'owner';

export interface ListFiltersOptions<K extends string, O extends string> {
  /** The tab's address: `/katas`, `/katas/mine`, or the route the attempts list is mounted on. */
  path: () => string;
  /** The text keys the form edits, in form order. */
  form: readonly K[];
  /** Every URL key but `sort`, `page` and `size`, read from its router-bound input: the form keys plus those set by a control (`forMe`, `state`). */
  inputs: Record<K, () => string | undefined> & Record<string, () => string | undefined>;
  sort: () => string | undefined;
  /** The order choices; the first is the default and stays out of the address. */
  orders: SegmentedOption<O>[];
  /** Turns the URL's parameters into api parameters: fixed context in, keys mapped or dropped. Applied to the facets too. */
  request?: (p: QueryParams) => QueryParams;
  /** The facet endpoint and whether the query text narrows its counts (kata-list-filters design.md Decision 6). */
  facets: { endpoint: string; q: boolean };
  /** Runs whenever the URL's parameters or order change, after the form has been refilled from them. Lists on
   * `PagedList` leave it out: its own effect watches the filters (numbered-paging design.md Decision 6). */
  reload?: () => void;
}

/** Lower-case value or nothing. */
export const slug = (s: string): string | null => s.trim().toLowerCase() || null;
export const ownerName = (s: string): string | null => s.trim().replace(/^@/, '') || null;
export const level = (s: string): string | null => {
  const v = s.trim().toLowerCase();
  return ['beginner', 'intermediate', 'advanced'].includes(v) ? v : null;
};
/** A whole number of minutes from 1 to 10000, also written as its chip text (`≤ 30 min`, `<= 30`, `30 min`). */
export const minutes = (s: string): string | null => {
  const v = /^(?:≤|<=)?\s*(\d+)\s*(?:min)?$/i.exec(s.trim())?.[1];
  return v !== undefined && +v >= 1 && +v <= 10000 ? String(+v) : null;
};
/** Chip text only: the URL keeps the raw value. */
export const capitalised = (v: string): string => v.charAt(0).toUpperCase() + v.slice(1);
export const atMost = (v: string): string => `≤ ${v} min`;
/** ponytail: fixed presets; any whole number is still accepted by `minutes`. */
export const presets: ComboSource = (term) =>
  ['15', '30', '60', '120'].filter((m) => m.startsWith(term.trim())).map((m): ComboOption => ({ value: m, label: `≤ ${m} min` }));

/**
 * The filter bar's state shared by the three list tabs (kata-list-filters design.md Decision 11): the URL
 * query is the state, the form only navigates. Create it in an injection context (a component field).
 */
export class ListFilters<K extends string, O extends string> {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly request: (p: QueryParams) => QueryParams;

  readonly form: FormGroup<Record<K, FormControl<string>>>;
  readonly orders: SegmentedOption<O>[];
  private readonly fallback: O;

  /** The URL's non-empty parameters (no `sort`, `page` or `size`). */
  readonly params = computed(() => {
    const p: Record<string, string> = {};
    for (const [k, read] of Object.entries(this.o.inputs)) {
      const v = read()?.trim();
      if (v) p[k] = v;
    }
    return p;
  });
  /** The URL's order; anything unknown is the default. */
  readonly order = computed<O>(() => this.orders.find((o) => o.value === this.o.sort())?.value ?? this.fallback);
  /** Any parameter in the URL: the bar offers "Clear". */
  readonly active = computed(() => Object.keys(this.params()).length > 0);
  /** The api parameters for the URL, without order and paging. */
  readonly apiParams = computed(() => this.request(this.params()));

  readonly slug = slug;
  readonly ownerName = ownerName;
  readonly level = level;
  readonly minutes = minutes;
  readonly capitalised = capitalised;
  readonly atMost = atMost;
  readonly presets = presets;
  readonly languages = this.facet('language');
  readonly tools = this.facet('tool');
  readonly topics = this.facet('topic');
  readonly difficulties = this.facet('difficulty');
  readonly owners = this.facet('owner');

  constructor(private readonly o: ListFiltersOptions<K, O>) {
    this.request = o.request ?? ((p) => p);
    this.orders = o.orders;
    this.fallback = o.orders[0].value;
    this.form = new FormGroup(
      Object.fromEntries(o.form.map((k) => [k, new FormControl('', { nonNullable: true })])) as Record<K, FormControl<string>>,
    );
    // Keyed on the parameters and the order only: a page change must not refill the form.
    effect(() => {
      const p = this.params();
      this.order();
      untracked(() => {
        this.form.reset(Object.fromEntries(o.form.map((k) => [k, p[k] ?? ''])) as never);
        o.reload?.();
      });
    });
  }

  /** The address query for the URL's parameters and `order`, without `page` and `size`. */
  query(order: O = this.order()): Record<string, string> {
    return { ...this.params(), ...(order !== this.fallback ? { sort: order } : {}) };
  }

  /** Commits the form: its text keys replace the URL's, the other keys, the order and `size` stay, `page` goes. */
  submit(): void {
    const v = this.form.getRawValue() as Record<string, unknown>;
    const q = this.query();
    for (const k of this.o.form) {
      const s = String(v[k] ?? '').trim(); // type=number inputs yield numbers or null
      if (s) q[k] = s;
      else delete q[k];
    }
    this.go(q);
  }

  /** Sets (or with null removes) one URL key, e.g. `state` from a segmented control. */
  set(key: string, value: string | null): void {
    const q = this.query();
    if (value) q[key] = value;
    else delete q[key];
    this.go(q);
  }

  sortBy(order: O | undefined): void {
    this.go(this.query(order ?? this.fallback));
  }

  /** Removes text and filters; the order is a view choice and stays. */
  clear(): void {
    const order = this.order();
    this.go(order === this.fallback ? {} : { sort: order });
  }

  /** A filter change shows the first page and keeps the page size (numbered-paging design.md Decision 4). */
  private go(queryParams: Record<string, string>): void {
    const size = this.router.parseUrl(this.router.url).queryParams['size'];
    void this.router.navigate([this.o.path()], { queryParams: size ? { ...queryParams, size } : queryParams });
  }

  /** Suggestions for one field in the context of the URL's other filters: never itself, `q` only when configured, no order or paging. */
  private facet(field: FacetField): ComboSource {
    return async (term) => {
      const { [field]: _own, ...context } = this.params();
      if (!this.o.facets.q) delete context['q'];
      const r = await this.api.get<FacetsResponse>(this.o.facets.endpoint, { ...this.request(context), field, term, limit: 10 });
      return r.values.map((v) => ({ value: v.value, count: v.count }));
    };
  }
}
