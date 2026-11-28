import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import {
  ApiClient,
  Combobox,
  Events,
  FilterBar,
  List,
  PagedList,
  Pager,
  SearchInput,
  Section,
  Segmented,
  type KataListPage,
  type KataSummary,
  type SearchSort,
} from '@katalog/shared';
import { KataRow } from '../../lists/kata-row';
import { ListFilters } from '../../lists/list-filters';
import { ProfileLayout } from './profile';

const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes'] as const;
const KATA_EVENTS = ['attempt.updated', 'attempt.deleted', 'submission.created', 'review.posted', 'review.requested', 'review.request.withdrawn'];

/**
 * `/:handle/katas`, the Katas tab: the owner's katas in a section card with the filters and orders of
 * `/katas/mine` and offset paging (profile-lists design.md Decisions 1, 5, 6). On the own profile the
 * api includes drafts and private katas, which the rows mark. Refreshes live like `/katas/mine`.
 */
@Component({
  imports: [ReactiveFormsModule, Combobox, FilterBar, KataRow, List, Pager, SearchInput, Section, Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="Katas" icon="my-katas">
      <kt-list label="Katas" [state]="list.state()" [error]="list.error()" [busy]="list.busy()" emptyText="No katas yet."
               noMatchText="No katas match." [count]="list.state() === 'ready' ? list.rows().length : null"
               [filtered]="filters.active()" (retry)="load()" (clear)="filters.clear()">
        <kt-filter-bar band [formGroup]="filters.form" [active]="filters.active()" (clear)="filters.clear()">
          <kt-search-input label="Filter katas" placeholder="Filter katas by name, title or summary"
                           [value]="filters.form.controls.q.value" (valueChange)="filters.form.controls.q.setValue($event)"
                           (committed)="filters.submit()" />
          <kt-combobox label="Language" tech formControlName="language" [source]="filters.languages" [normalize]="filters.slug" (committed)="filters.submit()" />
          <kt-combobox label="Tool" tech formControlName="tool" [source]="filters.tools" [normalize]="filters.slug" (committed)="filters.submit()" />
          <kt-combobox label="Topic" prefix="#" formControlName="topic" [source]="filters.topics" [normalize]="filters.slug" (committed)="filters.submit()" />
          <kt-combobox label="Difficulty" formControlName="difficulty" [source]="filters.difficulties" [normalize]="filters.level" [display]="filters.capitalised" (committed)="filters.submit()" />
          <kt-combobox label="Max minutes" inputMode="numeric" formControlName="maxMinutes" [source]="filters.presets" [normalize]="filters.minutes" [display]="filters.atMost" (committed)="filters.submit()" />
          <kt-segmented label="Sort" [options]="filters.orders" [value]="filters.order()" (valueChange)="filters.sortBy($event)" />
          <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length" (pageChange)="list.goTo($event)" />
        </kt-filter-bar>
        @for (k of list.rows(); track k.id) {
          <li ktKataRow [owner]="false" [mine]="layout.mine()" [kata]="k"></li>
        }
        <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
      </kt-list>
    </kt-section>
  `,
  styles: `
    kt-search-input { flex: 1 1 100%; }
  `,
})
export class ProfileKatas {
  readonly q = input<string>();
  readonly language = input<string>();
  readonly tool = input<string>();
  readonly topic = input<string>();
  readonly difficulty = input<string>();
  readonly maxMinutes = input<string>();
  readonly sort = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();
  protected readonly layout = inject(ProfileLayout);
  private readonly api = inject(ApiClient);
  private readonly handle = this.layout.profile()?.handle ?? '';

  protected readonly filters = new ListFilters({
    path: () => `/${this.handle}/katas`,
    form: textKeys,
    inputs: { q: this.q, language: this.language, tool: this.tool, topic: this.topic, difficulty: this.difficulty, maxMinutes: this.maxMinutes },
    sort: this.sort,
    orders: [
      { value: 'newest', label: 'Newest' },
      { value: 'title', label: 'Title' },
      { value: 'popular', label: 'Popular' },
      { value: 'stars', label: 'Most starred' },
    ] as { value: SearchSort; label: string }[],
    request: (p) => ({ ...p, owner: this.handle }),
    facets: { endpoint: '/api/v1/katas/facets', q: true },
  });

  protected readonly list = new PagedList<KataSummary>({
    id: 'profile.katas',
    page: this.page,
    size: this.size,
    watch: () => [this.filters.apiParams(), this.filters.order()],
    fetch: async (offset, limit) => {
      const order = this.filters.order();
      const r = await this.api.get<KataListPage>('/api/v1/katas', {
        ...this.filters.apiParams(),
        ...(order !== 'newest' ? { sort: order } : {}),
        offset,
        limit,
      });
      return { rows: r.katas, total: r.total ?? 0 };
    },
    url: () => ({ commands: ['/', this.handle, 'katas'], queryParams: this.filters.query() }),
  });

  constructor() {
    const events = inject(Events);
    events.on(['kata.version.published'], (e) => e.kata?.startsWith(`${this.handle}/`) ?? false, () => this.list.refresh());
    events.on(KATA_EVENTS, (e) => this.list.rows().some((k) => `${k.owner}/${k.name}` === e.kata), () => this.list.refresh());
  }

  protected load(): Promise<void> {
    return this.list.reload();
  }
}
