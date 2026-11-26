import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, Events, Action, Confirm, ErrorAlert, List, Page, Row, Time, type AdminUser, type ListState } from '@katalog/shared';
import { PendingCount } from '../../shell/pending-count';

@Component({
  selector: 'kt-approvals-page',
  imports: [RouterLink, Action, Confirm, ErrorAlert, List, Page, Row, Time],
  template: `
    <kt-page heading="Approvals" lede="Accounts waiting for an admin to let them in.">
      <kt-error-alert [error]="actionError()" />
      <kt-list label="Pending approvals" [state]="state()" [error]="error()" [busy]="busy()" [count]="users().length"
               emptyText="No one is waiting." (retry)="load()">
        @for (u of users(); track u.id) {
          <li ktRow>
            <a [routerLink]="['/users', u.id]">&#64;{{ u.handle }}</a>
            <span secondary>{{ u.email ?? 'no email' }} · {{ u.providers.length ? u.providers.join(', ') : 'password' }}</span>
            <span end>
              <span class="muted">requested <kt-time [value]="u.createdAt" /></span>
              <button ktAction tone="primary" type="button" [disabled]="busy()" (click)="act(u, 'approve')">Approve</button>
              <kt-confirm label="Reject" [confirmLabel]="'Reject and delete @' + u.handle" (confirmed)="act(u, 'reject')" />
            </span>
          </li>
        }
      </kt-list>
    </kt-page>
  `,
})
export class ApprovalsPage {
  private readonly api = inject(ApiClient);
  private readonly pending = inject(PendingCount);

  protected readonly users = signal<AdminUser[]>([]);
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null); // the load; hides the rows
  protected readonly actionError = signal<ApiError | null>(null); // approve/reject; rows stay
  protected readonly state = computed<ListState>(() => (this.error() ? 'error' : this.loaded() ? 'ready' : 'loading'));

  constructor() {
    void this.load();
    inject(Events).on(['admin.users.changed'], () => true, () => this.load(true));
  }

  /** `quiet` (a live refresh): no error state, a failure keeps the rows. */
  protected async load(quiet = false): Promise<void> {
    if (!quiet) this.error.set(null);
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', { status: 'pending', limit: 100 });
      this.users.set(r.users);
      this.loaded.set(true);
    } catch (e) {
      if (!quiet) this.error.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    }
  }

  protected async act(u: AdminUser, verb: 'approve' | 'reject'): Promise<void> {
    this.busy.set(true);
    this.actionError.set(null);
    try {
      await this.api.post(`/api/v1/admin/users/${u.id}/${verb}`);
      this.users.update((l) => l.filter((x) => x.id !== u.id));
    } catch (e) {
      const err = e instanceof ApiError ? e : new ApiError(0, 'unavailable', '');
      if (err.code === 'not_pending') await this.load(); // someone else decided meanwhile
      else this.actionError.set(err);
    } finally {
      this.busy.set(false);
      void this.pending.refresh();
    }
  }
}
