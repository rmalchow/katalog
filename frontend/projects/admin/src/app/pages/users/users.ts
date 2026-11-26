import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  ApiClient, ApiError, Action, ErrorAlert, Events, FilterBar, InstanceInfo, List, More, Page, Row, SearchInput, Status, Time, USER_STATUS,
  type AdminUser, type ListState,
} from '@katalog/shared';

const PAGE = 50;
const MAX = 100;

@Component({
  selector: 'kt-users-page',
  imports: [RouterLink, Action, ErrorAlert, FilterBar, List, More, Page, Row, SearchInput, Status, Time],
  template: `
    <kt-page heading="Users">
      <a actions ktAction tone="primary" icon="add" routerLink="/users/new" [disabledReason]="inviteDisabled()">Invite user</a>
      <kt-error-alert [error]="moreError()" />
      <kt-list label="Users" style="--cols: 10rem 1fr 1fr 5rem 10rem 7rem" [state]="state()" [error]="error()" [busy]="busy()"
               [count]="users().length" emptyText="No users match." [filtered]="filtered()" (retry)="load(false)" (clear)="clear()">
        <kt-filter-bar band [active]="filtered()" (clear)="clear()">
          <kt-search-input label="Search users" [(value)]="text" (committed)="navigate({ q: $event })" />
          <select aria-label="Status" [value]="status() ?? ''" (change)="navigate({ status: $any($event.target).value })">
            <option value="">All statuses</option>
            <option value="active">Active</option>
            <option value="pending">Pending approval</option>
            <option value="disabled">Disabled</option>
          </select>
        </kt-filter-bar>
        <div head><span>Handle</span><span>Name</span><span>Email</span><span>Role</span><span>Status</span><span>Joined</span></div>
        @for (u of users(); track u.id) {
          <li ktRow class="cols" [link]="['/users', u.id]">
            <span>&#64;{{ u.handle }}</span>
            <span data-label="Name">{{ u.displayName || '—' }}</span>
            <span data-label="Email">{{ u.email ?? '—' }}</span>
            <span data-label="Role">{{ u.role }}</span>
            <kt-status data-label="Status" [value]="u.status" [map]="userStatus" />
            <kt-time data-label="Joined" [value]="u.createdAt" mode="date" />
          </li>
        }
        <kt-more foot [shown]="users().length" [hasMore]="more()" [busy]="busy()" (more)="load(true)" />
      </kt-list>
    </kt-page>
  `,
  // The search takes the free width, as on /repositories; the select keeps its own.
  styles: `kt-search-input { flex: 1 1 12rem; }`,
})
export class UsersPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly info = inject(InstanceInfo);
  protected readonly userStatus = USER_STATUS;

  readonly q = input<string>();
  readonly status = input<string>();

  protected readonly users = signal<AdminUser[]>([]);
  protected readonly more = signal(false);
  protected readonly busy = signal(false);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null); // a fresh query; hides the rows
  protected readonly moreError = signal<ApiError | null>(null); // "Load more"; rows stay
  protected readonly text = signal('');
  protected readonly filtered = computed(() => !!this.q() || !!this.status());
  protected readonly inviteDisabled = computed(() => (this.info.instance()?.passwordAuth === false ? 'Invitations need password sign-in' : undefined));
  protected readonly state = computed<ListState>(() => (this.error() ? 'error' : this.loaded() ? 'ready' : 'loading'));
  private seq = 0;

  constructor() {
    effect(() => this.text.set(this.q() ?? ''));
    effect(() => {
      this.q();
      this.status();
      void this.load(false);
    });
    inject(Events).on(['admin.users.changed'], () => true, () => this.load(false, true));
  }

  protected clear(): void {
    this.text.set('');
    this.navigate({ q: '', status: '' });
  }

  protected navigate(params: { q?: string; status?: string }): void {
    void this.router.navigate([], {
      queryParams: Object.fromEntries(Object.entries(params).map(([k, v]) => [k, v || null])),
      queryParamsHandling: 'merge',
    });
  }

  /**
   * `quiet` (a live refresh): re-requests from the start with a limit covering the rows shown (api
   * maximum 100), without loading or error state; a failure keeps the rows.
   */
  protected async load(append: boolean, quiet = false): Promise<void> {
    const seq = ++this.seq;
    const limit = quiet ? Math.min(MAX, Math.max(PAGE, this.users().length)) : PAGE;
    const params: Record<string, string | number> = { limit };
    if (this.q()) params['q'] = this.q()!;
    if (this.status()) params['status'] = this.status()!;
    if (append) params['after'] = this.users().at(-1)!.id;
    if (!quiet) {
      this.busy.set(true);
      this.error.set(null);
      this.moreError.set(null);
    }
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', params);
      if (seq !== this.seq) return; // a newer query superseded this one
      this.users.update((u) => (append ? [...u, ...r.users] : r.users));
      this.more.set(r.users.length === limit);
      this.loaded.set(true);
    } catch (e) {
      if (seq === this.seq && !quiet) (append ? this.moreError : this.error).set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    } finally {
      if (seq === this.seq) this.busy.set(false);
    }
  }
}
