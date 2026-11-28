import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  ApiClient, Action, Events, FilterBar, Icon, InstanceInfo, List, PagedList, Pager, Page, Row, SearchInput, Status, Time, USER_STATUS,
  type AdminUser,
} from '@katalog/shared';


@Component({
  selector: 'kt-users-page',
  imports: [RouterLink, Action, FilterBar, Icon, List, Pager, Page, Row, SearchInput, Status, Time],
  template: `
    <kt-page heading="Users">
      <a actions ktAction tone="primary" icon="add" routerLink="/users/new" [disabledReason]="inviteDisabled()">Invite user</a>
      <kt-list label="Users" style="--cols: minmax(9rem, 1.3fr) minmax(10rem, 1.5fr) 4rem 7.5rem 3.5rem 4.5rem 6.5rem 6.5rem" [state]="list.state()" [error]="list.error()" [busy]="list.busy()"
               [count]="users().length" emptyText="No users match." [filtered]="filtered()" (retry)="list.reload()" (clear)="clear()">
        <kt-filter-bar band [active]="filtered()" (clear)="clear()">
          <kt-search-input label="Search users" [(value)]="text" (committed)="navigate({ q: $event })" />
          <select aria-label="Status" [value]="status() ?? ''" (change)="navigate({ status: $any($event.target).value })">
            <option value="">All statuses</option>
            <option value="active">Active</option>
            <option value="pending">Pending approval</option>
            <option value="disabled">Disabled</option>
          </select>
          <select aria-label="Role" [value]="role() ?? ''" (change)="navigate({ role: $any($event.target).value })">
            <option value="">All roles</option>
            <option value="admin">Admins</option>
            <option value="user">Users</option>
          </select>
          <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="users().length" (pageChange)="list.goTo($event)" />
        </kt-filter-bar>
        <div head>
          <span>User</span><span>Email</span><span>Role</span><span>Status</span>
          <span class="n">Katas</span><span class="n">Attempts</span><span>Last seen</span><span>Joined</span>
        </div>
        @for (u of users(); track u.id) {
          <li ktRow class="cols" [link]="['/users', u.id]">
            <span class="who"><span>&#64;{{ u.handle }}</span>@if (u.displayName) {<span class="sub">{{ u.displayName }}</span>}</span>
            <span data-label="Email" class="email">
              @if (u.email) {
                {{ u.email }}
                <kt-icon [name]="u.emailVerified ? 'ok' : 'warn'" [label]="u.emailVerified ? 'verified' : 'not verified'"
                         [class.ok]="u.emailVerified" [class.warn]="!u.emailVerified" />
              } @else { — }
            </span>
            <span data-label="Role">{{ u.role }}</span>
            <kt-status data-label="Status" [value]="u.status" [map]="userStatus" />
            <span data-label="Katas" class="n">{{ u.katas }}</span>
            <span data-label="Attempts" class="n">{{ u.attempts }}</span>
            <span data-label="Last seen">@if (u.lastSeenAt) { <kt-time [value]="u.lastSeenAt" /> } @else { — }</span>
            <kt-time data-label="Joined" [value]="u.createdAt" mode="date" />
          </li>
        }
        <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="users().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
      </kt-list>
    </kt-page>
  `,
  // The search takes the free width, as on /repositories; the selects keep their own. Counts are
  // right-aligned numbers on wide screens; on narrow ones every cell is labelled and left-aligned.
  styles: `
    kt-search-input { flex: 1 1 12rem; }
    .who { display: flex; flex-direction: column; min-width: 0; }
    .sub { color: var(--color-text-muted); font-size: var(--font-size-s); }
    .email { overflow-wrap: anywhere; }
    .email kt-icon { vertical-align: -0.125em; margin-left: var(--space-1); }
    .email kt-icon.ok { color: var(--tone-ok); }
    .email kt-icon.warn { color: var(--tone-warn); }
    .n { font-variant-numeric: tabular-nums; }
    @container (min-width: 48rem) { .n { text-align: right; padding-right: var(--space-3); } }
  `,
})
export class UsersPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly info = inject(InstanceInfo);
  protected readonly userStatus = USER_STATUS;

  readonly q = input<string>();
  readonly status = input<string>();
  readonly role = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  protected readonly text = signal('');
  protected readonly filtered = computed(() => !!this.q() || !!this.status() || !!this.role());
  protected readonly inviteDisabled = computed(() => (this.info.instance()?.passwordAuth === false ? 'Invitations need password sign-in' : undefined));

  /** Offset pages with a total (numbered-paging design.md Decision 10); filters live in the URL. */
  protected readonly list = new PagedList<AdminUser>({
    id: 'admin.users',
    page: this.page,
    size: this.size,
    watch: () => [this.q(), this.status(), this.role()],
    fetch: async (offset, limit) => {
      const r = await this.api.get<{ users: AdminUser[]; total: number }>('/api/v1/admin/users', { ...this.filters(), offset, limit });
      return { rows: r.users, total: r.total ?? r.users.length };
    },
    url: () => ({ commands: ['/users'], queryParams: this.filters() }),
  });
  protected readonly users = this.list.rows;

  constructor() {
    effect(() => this.text.set(this.q() ?? ''));
    inject(Events).on(['admin.users.changed'], () => true, () => this.list.refresh());
  }

  private filters(): Record<string, string> {
    const p: Record<string, string> = {};
    if (this.q()) p['q'] = this.q()!;
    if (this.status()) p['status'] = this.status()!;
    if (this.role()) p['role'] = this.role()!;
    return p;
  }

  protected clear(): void {
    this.text.set('');
    this.navigate({ q: '', status: '', role: '' });
  }

  /** A filter change shows the first page; the page size stays. */
  protected navigate(params: { q?: string; status?: string; role?: string }): void {
    void this.router.navigate([], {
      queryParams: { ...Object.fromEntries(Object.entries(params).map(([k, v]) => [k, v || null])), page: null },
      queryParamsHandling: 'merge',
    });
  }
}
