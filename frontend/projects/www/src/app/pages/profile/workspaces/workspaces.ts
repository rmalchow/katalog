import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import {
  Action,
  ApiClient,
  Badge,
  Events,
  FilterBar,
  List,
  PagedList,
  Pager,
  Row,
  SearchInput,
  Section,
  Segmented,
  Session,
  Time,
  type Workspace,
  type WorkspaceListPage,
} from '@katalog/shared';
import { ListFilters } from '../../../lists/list-filters';

/**
 * `/<me>/workspaces`, a tab of the profile: the own workspaces in a section card, filtered by text and
 * outdated, paged with kt-pager (numbered-paging) (profile-lists design.md Decisions 2, 3, 5, 6).
 */
@Component({
  selector: 'kt-workspaces-page',
  imports: [ReactiveFormsModule, RouterLink, Action, Badge, FilterBar, List, Pager, Row, SearchInput, Section, Segmented, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="Workspaces" icon="workspace">
      <a actions ktAction tone="primary" icon="add" [routerLink]="['/', handle(), 'workspaces', 'new']">New workspace</a>
      <p class="muted">A workspace is a repository with your persona and agent set up.</p>
      <kt-list label="Workspaces" [state]="list.state()" [error]="list.error()" [busy]="list.busy()" emptyText="No workspaces yet."
               noMatchText="No workspaces match." [count]="list.state() === 'ready' ? list.rows().length : null"
               [filtered]="filters.active()" (retry)="load()" (clear)="filters.clear()">
        <kt-filter-bar band [formGroup]="filters.form" [active]="filters.active()" (clear)="filters.clear()">
          <kt-search-input label="Filter your workspaces" placeholder="Filter your workspaces by name, persona or agent"
                           [value]="filters.form.controls.q.value" (valueChange)="filters.form.controls.q.setValue($event)"
                           (committed)="filters.submit()" />
          <kt-segmented label="Show" [options]="choices" [value]="choice()" (valueChange)="filters.set('outdated', $event ?? null)" />
          <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length" (pageChange)="list.goTo($event)" />
        </kt-filter-bar>
        @for (w of list.rows(); track w.id) {
          <li ktRow [link]="['/', handle(), 'workspaces', w.id]">
            {{ w.name }}
            <span secondary>{{ w.objective ? w.objective + ' · ' : '' }}{{ w.persona.title }} · {{ w.agent.title }}</span>
            <span end>
              @if (w.outdated) { <kt-badge tone="warn">Outdated</kt-badge> }
              @if (w.generatedAt) { <span class="muted">generated <kt-time [value]="w.generatedAt" /></span> }
            </span>
          </li>
        }
        <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
      </kt-list>
    </kt-section>
  `,
  styles: `
    p { margin: 0; }
    kt-search-input { flex: 1 1 16rem; }
  `,
})
export class WorkspacesPage {
  readonly q = input<string>();
  readonly outdated = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  protected readonly handle = computed(() => this.session.me()?.handle ?? '');

  protected readonly choices: { label: string; value: 'true' | 'false' | null }[] = [
    { label: 'All', value: null },
    { label: 'Outdated', value: 'true' },
    { label: 'Up to date', value: 'false' },
  ];
  protected readonly choice = () => this.choices.find((c) => c.value === this.outdated())?.value ?? null;

  // ponytail: ListFilters with one fixed order and no facets; the api has no order or facet for workspaces (Decisions 3, 4).
  protected readonly filters = new ListFilters({
    path: () => `/${this.handle()}/workspaces`,
    form: ['q'] as const,
    inputs: { q: this.q, outdated: () => (['true', 'false'].includes(this.outdated() ?? '') ? this.outdated() : undefined) },
    sort: () => undefined,
    orders: [{ value: 'newest', label: 'Newest' }],
    facets: { endpoint: '', q: false },
  });

  protected readonly list = new PagedList<Workspace>({
    id: 'workspaces',
    page: this.page,
    size: this.size,
    watch: () => [this.filters.apiParams(), this.filters.order()],
    fetch: async (offset, limit) => {
      const r = await this.api.get<WorkspaceListPage>('/api/v1/workspaces', { ...this.filters.apiParams(), offset, limit });
      return { rows: r.workspaces, total: r.total ?? 0 };
    },
    url: () => ({ commands: ['/', this.handle(), 'workspaces'], queryParams: this.filters.query() }),
  });

  constructor() {
    inject(Events).on(['workspace.updated', 'workspace.deleted'], () => true, () => this.list.refresh());
  }

  protected load(): Promise<void> {
    return this.list.reload();
  }
}
