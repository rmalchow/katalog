import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import {
  ApiClient,
  Combobox,
  CopyCommand,
  Events,
  FilterBar,
  List,
  PagedList,
  Pager,
  SearchInput,
  Section,
  Segmented,
  Session,
  type KataListPage,
  type KataSummary,
  type SearchSort,
} from '@katalog/shared';
import { KataRow } from '../../lists/kata-row';
import { ListFilters } from '../../lists/list-filters';

const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes'] as const;
const KATA_EVENTS = ['attempt.updated', 'attempt.deleted', 'submission.created', 'review.posted', 'review.requested', 'review.request.withdrawn'];

/**
 * `/katas/mine`, the My katas tab: the user's katas including drafts; counts and open review requests
 * come with the listing (kata-lists design.md Decisions 3, 11). Filters, order and offset paging from
 * the listing itself, not the search (kata-list-filters design.md Decisions 1, 4).
 */
@Component({
  imports: [ReactiveFormsModule, Combobox, CopyCommand, FilterBar, KataRow, List, Pager, SearchInput, Section, Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-list label="My katas" illustration="empty" [state]="list.state()" [error]="list.error()" [busy]="list.busy()"
             [count]="list.state() === 'ready' ? list.rows().length : null" [filtered]="filters.active()"
             (retry)="load()" (clear)="filters.clear()">
      <kt-filter-bar band [formGroup]="filters.form" [active]="filters.active()" (clear)="filters.clear()">
        <kt-search-input label="Filter your katas" placeholder="Filter your katas by name, title or summary"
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
      <p empty>You have no katas yet. Write one with the command below.</p>
      @for (k of list.rows(); track k.id) {
        <li ktKataRow mine [kata]="k"></li>
      }
      <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
    </kt-list>

    <kt-section heading="Write a kata" icon="my-katas">
      <p class="muted">Create a kata skeleton with the CLI, then push it and tag a version to publish it.</p>
      <kt-copy-command command="katalog kata init my-kata" />
    </kt-section>
  `,
  styles: `
    /* The list card and the "Write a kata" section are stacked with the page's usual section gap. */
    :host { display: flex; flex-direction: column; gap: var(--space-5); }
    p { margin: 0; }
    kt-search-input { flex: 1 1 100%; }
  `,
})
export class MyKatasPage {
  readonly q = input<string>();
  readonly language = input<string>();
  readonly tool = input<string>();
  readonly topic = input<string>();
  readonly difficulty = input<string>();
  readonly maxMinutes = input<string>();
  readonly sort = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);

  protected readonly filters = new ListFilters({
    path: () => '/katas/mine',
    form: textKeys,
    inputs: { q: this.q, language: this.language, tool: this.tool, topic: this.topic, difficulty: this.difficulty, maxMinutes: this.maxMinutes },
    sort: this.sort,
    orders: [
      { value: 'newest', label: 'Newest' },
      { value: 'title', label: 'Title' },
      { value: 'popular', label: 'Popular' },
      { value: 'stars', label: 'Most starred' },
    ] as { value: SearchSort; label: string }[],
    request: (p) => ({ ...p, owner: this.session.me()?.handle ?? '' }),
    facets: { endpoint: '/api/v1/katas/facets', q: true },
  });

  protected readonly list = new PagedList<KataSummary>({
    id: 'katas.mine',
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
    url: () => ({ commands: ['/katas/mine'], queryParams: this.filters.query() }),
  });

  constructor() {
    const events = inject(Events);
    events.on(['kata.version.published'], () => true, () => this.list.refresh());
    events.on(KATA_EVENTS, (e) => this.list.rows().some((k) => `${k.owner}/${k.name}` === e.kata), () => this.list.refresh());
  }

  protected load(): Promise<void> {
    return this.list.reload();
  }
}
