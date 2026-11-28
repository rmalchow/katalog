import { Component, inject, input } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, Badge, FilterBar, List, PagedList, Pager, Page, Row, SearchInput, Time, VISIBILITY_LABEL, type Repository } from '@katalog/shared';

/** Read-only repository list; filters and page live in the URL query (?kind=&owner=&q=&page=&size=). */
@Component({
  selector: 'kt-repositories-page',
  imports: [Page, List, Row, Badge, Time, FilterBar, SearchInput, Pager],
  template: `
    <kt-page heading="Repositories" lede="Workspaces are private and not listed.">
      <kt-list label="Repositories" style="--cols: 8rem 1fr 7rem 8rem 7rem"
               [state]="list.state()" [error]="list.error()" [busy]="list.busy()" [count]="items().length"
               [filtered]="!!(kind() || owner() || q())" emptyText="No repositories match." (clear)="clear()" (retry)="list.reload()">
        <kt-filter-bar band [active]="!!(kind() || owner() || q())" (clear)="clear()">
          <kt-search-input label="Search names" placeholder="Name" [value]="q() ?? ''" (committed)="set('q', $event.trim())" />
          <input type="text" aria-label="Owner" placeholder="Owner" [value]="owner() ?? ''" (change)="set('owner', $any($event.target).value.trim())" />
          <select aria-label="Kind" [value]="kind() ?? ''" (change)="set('kind', $any($event.target).value)">
            <option value="">All kinds</option>
            @for (x of kinds; track x) {
              <option [value]="x" [selected]="x === kind()">{{ kindLabel(x) }}</option>
            }
          </select>
          <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="items().length" (pageChange)="list.goTo($event)" />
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
        <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="items().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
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
  readonly page = input<string>();
  readonly size = input<string>();

  /** Offset pages with a total (numbered-paging design.md Decision 10). */
  protected readonly list = new PagedList<Repository>({
    id: 'admin.repositories',
    page: this.page,
    size: this.size,
    watch: () => [this.kind(), this.owner(), this.q()],
    fetch: async (offset, limit) => {
      const r = await this.api.get<{ repositories: Repository[]; total: number }>('/api/v1/admin/repositories', { ...this.filters(), offset, limit });
      return { rows: r.repositories, total: r.total ?? r.repositories.length };
    },
    url: () => ({ commands: ['/repositories'], queryParams: this.filters() }),
  });
  protected readonly items = this.list.rows;

  private filters(): Record<string, string> {
    const p: Record<string, string> = {};
    if (this.kind()) p['kind'] = this.kind()!;
    if (this.owner()) p['owner'] = this.owner()!;
    if (this.q()) p['q'] = this.q()!;
    return p;
  }

  /** A filter change shows the first page; the page size stays. */
  protected set(key: 'kind' | 'owner' | 'q', value: string): void {
    void this.router.navigate([], { queryParams: { [key]: value || null, page: null }, queryParamsHandling: 'merge' });
  }

  protected clear(): void {
    void this.router.navigate([], { queryParams: { kind: null, owner: null, q: null, page: null }, queryParamsHandling: 'merge' });
  }
}
