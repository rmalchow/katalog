import { Component, effect, inject, input, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { Router, RouterLink } from '@angular/router';
import { ApiClient, ApiError, ErrorAlert, type AdminUser } from '@katalog/shared';

const PAGE = 50;

@Component({
  selector: 'kt-users-page',
  imports: [RouterLink, DatePipe, ErrorAlert],
  template: `
    <div class="stack">
      <div class="cluster">
        <h1>Users</h1>
        <a routerLink="/users/new" class="button">Invite user</a>
      </div>
      <div class="cluster">
        <label>Search
          <input type="search" [value]="q() ?? ''" (input)="typed($any($event.target).value)" />
        </label>
        <label>Status
          <select [value]="status() ?? ''" (change)="navigate({ status: $any($event.target).value })">
            <option value="">all</option>
            <option value="active">active</option>
            <option value="pending">pending</option>
            <option value="disabled">disabled</option>
          </select>
        </label>
      </div>
      <kt-error-alert [error]="error()" />
      @if (loaded() && users().length === 0) {
        <p class="muted">No users match.</p>
      } @else {
        <table>
          <thead>
            <tr><th>Handle</th><th>Name</th><th>Email</th><th>Role</th><th>Status</th><th>Sign-in</th><th>Joined</th></tr>
          </thead>
          <tbody>
            @for (u of users(); track u.id) {
              <tr>
                <td><a [routerLink]="['/users', u.id]">{{ u.handle }}</a></td>
                <td>{{ u.displayName || '—' }}</td>
                <td>{{ u.email ?? '—' }}@if (u.email && u.emailVerified) { ✓ }</td>
                <td>{{ u.role }}</td>
                <td>{{ u.status }}</td>
                <td>{{ methods(u) }}</td>
                <td>{{ u.createdAt | date: 'yyyy-MM-dd' }}</td>
              </tr>
            }
          </tbody>
        </table>
      }
      @if (more()) {
        <p><button type="button" class="secondary" [disabled]="busy()" (click)="load(true)">Load more</button></p>
      }
    </div>
  `,
})
export class UsersPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);

  readonly q = input<string>();
  readonly status = input<string>();

  protected readonly users = signal<AdminUser[]>([]);
  protected readonly more = signal(false);
  protected readonly busy = signal(false);
  protected readonly loaded = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  private timer: ReturnType<typeof setTimeout> | undefined;
  private seq = 0;

  constructor() {
    effect(() => {
      this.q();
      this.status();
      void this.load(false);
    });
  }

  protected methods(u: AdminUser): string {
    return [...(u.hasPassword ? ['password'] : []), ...u.providers].join(', ') || '—';
  }

  protected typed(value: string): void {
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.navigate({ q: value }), 300);
  }

  protected navigate(params: { q?: string; status?: string }): void {
    void this.router.navigate([], {
      queryParams: Object.fromEntries(Object.entries(params).map(([k, v]) => [k, v || null])),
      queryParamsHandling: 'merge',
    });
  }

  protected async load(append: boolean): Promise<void> {
    const seq = ++this.seq;
    const params: Record<string, string | number> = { limit: PAGE };
    if (this.q()) params['q'] = this.q()!;
    if (this.status()) params['status'] = this.status()!;
    if (append) params['after'] = this.users().at(-1)!.id;
    this.busy.set(true);
    this.error.set(null);
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', params);
      if (seq !== this.seq) return; // a newer query superseded this one
      this.users.update((u) => (append ? [...u, ...r.users] : r.users));
      this.more.set(r.users.length === PAGE);
      this.loaded.set(true);
    } catch (e) {
      if (seq === this.seq) this.error.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    } finally {
      if (seq === this.seq) this.busy.set(false);
    }
  }
}
