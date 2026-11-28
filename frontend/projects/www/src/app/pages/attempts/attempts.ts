import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import {
  ApiClient,
  Combobox,
  Events,
  FilterBar,
  List,
  PagedList,
  Pager,
  SearchInput,
  Segmented,
  type Attempt,
  type AttemptPage,
  type AttemptSort,
  type QueryParams,
} from '@katalog/shared';
import { AttemptRow } from '../../lists/attempt-row';
import { ListFilters } from '../../lists/list-filters';

type Choice = 'open' | 'needs_corrections' | 'completed' | null;
const textKeys = ['q', 'language', 'tool', 'topic', 'difficulty', 'maxMinutes', 'owner'] as const;

/**
 * The URL's `state` as api parameters (kata-list-filters design.md Decision 7): needs corrections is a
 * `status`, open and completed pass through, anything else means all.
 */
function stateParams({ state, ...p }: QueryParams): QueryParams {
  if (state === 'needs_corrections') return { ...p, status: state };
  return state === 'open' || state === 'completed' ? { ...p, state } : p;
}

/**
 * `/katas/attempts`, the My attempts tab (kata-lists design.md Decisions 3, 5), and `/<me>/attempts`
 * (profile-hub). No heading of its own; navigation stays on the route it is mounted on.
 */
@Component({
  selector: 'kt-attempts-page',
  imports: [ReactiveFormsModule, RouterLink, AttemptRow, Combobox, FilterBar, List, Pager, SearchInput, Segmented],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-list label="My attempts" illustration="empty" [state]="list.state()" [error]="list.error()" [busy]="list.busy()"
             [count]="list.state() === 'ready' ? list.rows().length : null" [filtered]="filters.active()"
             (retry)="load()" (clear)="filters.clear()">
      <kt-filter-bar band [formGroup]="filters.form" [active]="filters.active()" (clear)="filters.clear()">
        <kt-search-input label="Filter your attempts" placeholder="Filter your attempts by kata name, title or summary"
                         [value]="filters.form.controls.q.value" (valueChange)="filters.form.controls.q.setValue($event)"
                         (committed)="filters.submit()" />
        <kt-combobox label="Language" tech formControlName="language" [source]="filters.languages" [normalize]="filters.slug" (committed)="filters.submit()" />
        <kt-combobox label="Tool" tech formControlName="tool" [source]="filters.tools" [normalize]="filters.slug" (committed)="filters.submit()" />
        <kt-combobox label="Topic" prefix="#" formControlName="topic" [source]="filters.topics" [normalize]="filters.slug" (committed)="filters.submit()" />
        <kt-combobox label="Difficulty" formControlName="difficulty" [source]="filters.difficulties" [normalize]="filters.level" [display]="filters.capitalised" (committed)="filters.submit()" />
        <kt-combobox label="Max minutes" inputMode="numeric" formControlName="maxMinutes" [source]="filters.presets" [normalize]="filters.minutes" [display]="filters.atMost" (committed)="filters.submit()" />
        <kt-combobox label="Owner" prefix="@" formControlName="owner" [source]="filters.owners" [normalize]="filters.ownerName" (committed)="filters.submit()" />
        <kt-segmented label="Show" [options]="choices" [value]="choice()" (valueChange)="filters.set('state', $event ?? null)" />
        <kt-segmented label="Sort" [options]="filters.orders" [value]="filters.order()" (valueChange)="filters.sortBy($event)" />
        <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length" (pageChange)="list.goTo($event)" />
      </kt-filter-bar>
      <span empty>No attempts yet. <a routerLink="/katas">Find a kata</a></span>
      @for (a of list.rows(); track a.id) {
        <li ktAttemptRow [attempt]="a"></li>
      }
      <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
    </kt-list>
  `,
  styles: `
    kt-search-input { flex: 1 1 100%; }
  `,
})
export class AttemptsPage {
  readonly q = input<string>();
  readonly language = input<string>();
  readonly tool = input<string>();
  readonly topic = input<string>();
  readonly difficulty = input<string>();
  readonly maxMinutes = input<string>();
  readonly owner = input<string>();
  /** `open`, `needs_corrections` or `completed`; anything else means all. */
  readonly state = input<string>();
  readonly sort = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  /** The route this list is mounted on: `/katas/attempts` or `/<me>/attempts`. */
  private readonly path = () => this.router.url.split(/[?#]/)[0];

  protected readonly choices: { label: string; value: Choice }[] = [
    { label: 'All', value: null },
    { label: 'Open', value: 'open' },
    { label: 'Needs corrections', value: 'needs_corrections' },
    { label: 'Completed', value: 'completed' },
  ];
  protected readonly choice = () => this.choices.find((c) => c.value === this.state())?.value ?? null;

  protected readonly filters = new ListFilters({
    path: this.path,
    form: textKeys,
    inputs: {
      q: this.q, language: this.language, tool: this.tool, topic: this.topic, difficulty: this.difficulty,
      maxMinutes: this.maxMinutes, owner: this.owner, state: this.state,
    },
    sort: this.sort,
    orders: [
      { value: 'activity', label: 'Last activity' },
      { value: 'started', label: 'Started' },
      { value: 'title', label: 'Title' },
    ] as { value: AttemptSort; label: string }[],
    request: stateParams,
    facets: { endpoint: '/api/v1/attempts/facets', q: true },
  });

  protected readonly list = new PagedList<Attempt>({
    id: 'katas.attempts',
    page: this.page,
    size: this.size,
    watch: () => [this.filters.apiParams(), this.filters.order()],
    fetch: async (offset, limit) => {
      const order = this.filters.order();
      const r = await this.api.get<AttemptPage>('/api/v1/attempts', {
        ...this.filters.apiParams(),
        ...(order !== 'activity' ? { sort: order } : {}),
        ...(offset ? { offset } : {}),
        limit,
      });
      return { rows: r.attempts, total: r.total ?? 0 };
    },
    url: () => ({ commands: [this.path()], queryParams: this.filters.query() }),
  });

  constructor() {
    inject(Events).on(['attempt.updated', 'submission.created', 'review.posted'], () => true, () => this.list.refresh());
  }

  protected load(): Promise<void> {
    return this.list.reload();
  }
}
