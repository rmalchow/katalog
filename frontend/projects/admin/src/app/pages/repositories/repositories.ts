import { Component, effect, inject, input, signal } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, Badge, FilterBar, List, More, Page, Row, SearchInput, Time, VISIBILITY_LABEL, type Repository } from '@katalog/shared';

const PAGE = 50;

/** Read-only repository list; filters live in the URL query (?kind=&owner=&q=). */
@Component({
  selector: 'kt-repositories-page',
  imports: [Page, List, Row, Badge, Time, FilterBar, SearchInput, More],
  template: `
    <kt-page heading="Repositories" lede="Workspaces are private and not listed.">
      <kt-list label="Repositories" style="--cols: 8rem 1fr 7rem 8rem 7rem"
               [state]="error() ? 'error' : loaded() ? 'ready' : 'loading'" [error]="error()" [count]="items().length"
               [filtered]="!!(kind() || owner() || q())" emptyText="No repositories match." (clear)="clear()" (retry)="reload()">
        <kt-filter-bar band [active]="!!(kind() || owner() || q())" (clear)="clear()">
          <kt-search-input label="Search names" placeholder="Name" [value]="q() ?? ''" (committed)="set('q', $event.trim())" />
          <input type="text" aria-label="Owner" placeholder="Owner" [value]="owner() ?? ''" (change)="set('owner', $any($event.target).value.trim())" />
          <select aria-label="Kind" [value]="kind() ?? ''" (change)="set('kind', $any($event.target).value)">
            <option value="">All kinds</option>
            @for (x of kinds; track x) {
              <option [value]="x" [selected]="x === kind()">{{ kindLabel(x) }}</option>
            }
          </select>
        </kt-filter-bar>
        <div head><span>Owner</span><span>Name</span><span>Kind</span><span>Visibility</span><span>Created</span></div>
        @for (r of items(); track r.id) {
          <li ktRow class="cols">
            <span data-label="Owner">{{ r.owner }}</span>
            <span data-label="Name">{{ r.name }}</span>
            <span data-label="Kind"><kt-badge>{{ r.kind }}</kt-badge></span>
            <span data-label="Visibility">{{ labels[r.visibility] }}</span>
            <kt-time data-label="Created" [value]="r.createdAt" mode="date" />
          </li>
        }
        <kt-more foot [shown]="items().length" [hasMore]="more()" (more)="loadMore()" />
      </kt-list>
    </kt-page>
  `,
  // Search and owner share the free width (search first, like the other list pages); the select keeps its own.
  styles: `kt-search-input, input { flex: 1 1 12rem; width: auto; }`,
})
export class RepositoriesPage {
  protected readonly labels = VISIBILITY_LABEL;
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  readonly kind = input<string>();
  readonly owner = input<string>();
  readonly q = input<string>();
  protected readonly kinds = ['kata', 'attempt', 'persona', 'agent'];
  protected kindLabel(k: string): string {
    return k[0].toUpperCase() + k.slice(1);
  }
  protected readonly items = signal<Repository[]>([]);
  protected readonly more = signal(false);
  protected readonly loaded = signal(false);
  protected readonly error = signal<unknown>(null);

  constructor() {
    effect(() => void this.fetch(this.kind(), this.owner(), this.q(), null));
  }

  private async fetch(kind?: string, owner?: string, q?: string, after: string | null = null): Promise<void> {
    const params: Record<string, string | number> = { limit: PAGE };
    if (kind) params['kind'] = kind;
    if (owner) params['owner'] = owner;
    if (q) params['q'] = q;
    if (after) params['after'] = after;
    this.error.set(null);
    try {
      const { repositories } = await this.api.get<{ repositories: Repository[] }>('/api/v1/admin/repositories', params);
      this.items.update((cur) => (after ? [...cur, ...repositories] : repositories));
      this.more.set(repositories.length === PAGE);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(e);
    }
  }

  protected loadMore(): Promise<void> {
    return this.fetch(this.kind(), this.owner(), this.q(), this.items().at(-1)?.id ?? null);
  }

  protected reload(): Promise<void> {
    return this.fetch(this.kind(), this.owner(), this.q(), null);
  }

  protected set(key: 'kind' | 'owner' | 'q', value: string): void {
    void this.router.navigate([], { queryParams: { [key]: value || null }, queryParamsHandling: 'merge' });
  }

  protected clear(): void {
    void this.router.navigate([], { queryParams: { kind: null, owner: null, q: null } });
  }
}
