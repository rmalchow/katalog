import { Component, inject, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, ConfirmDialog, ErrorAlert, type AdminUser } from '@katalog/shared';
import { PendingCount } from '../../shell/pending-count';

@Component({
  selector: 'kt-approvals-page',
  imports: [RouterLink, DatePipe, ErrorAlert, ConfirmDialog],
  template: `
    <div class="stack">
      <h1>Approvals</h1>
      <kt-error-alert [error]="error()" />
      @if (loaded() && users().length === 0) {
        <p class="muted">No one is waiting.</p>
      }
      @for (u of users(); track u.id) {
        <article class="card stack">
          <p>
            <a [routerLink]="['/users', u.id]"><strong>&#64;{{ u.handle }}</strong></a>
            {{ u.email ?? '' }}
          </p>
          <p class="muted">
            {{ u.providers.length ? u.providers.join(', ') : 'password' }} · requested {{ u.createdAt | date: 'yyyy-MM-dd HH:mm' }}
          </p>
          <p class="cluster">
            <button type="button" [disabled]="busy()" (click)="act(u, 'approve')">Approve</button>
            <button type="button" class="danger" [disabled]="busy()" (click)="target = u; rejecting.open()">Reject</button>
          </p>
        </article>
      }
      <kt-confirm-dialog #rejecting heading="Reject this user?" confirmLabel="Reject" danger (confirmed)="act(target!, 'reject')">
        Rejecting deletes the account of &#64;{{ target?.handle }}. This cannot be undone.
      </kt-confirm-dialog>
    </div>
  `,
})
export class ApprovalsPage {
  private readonly api = inject(ApiClient);
  private readonly pending = inject(PendingCount);

  protected readonly users = signal<AdminUser[]>([]);
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<ApiError | null>(null);
  protected target: AdminUser | null = null;

  constructor() {
    void this.load();
  }

  private async load(): Promise<void> {
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', { status: 'pending', limit: 100 });
      this.users.set(r.users);
      this.loaded.set(true);
    } catch (e) {
      this.error.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    }
  }

  protected async act(u: AdminUser, verb: 'approve' | 'reject'): Promise<void> {
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.post(`/api/v1/admin/users/${u.id}/${verb}`);
      this.users.update((l) => l.filter((x) => x.id !== u.id));
    } catch (e) {
      const err = e instanceof ApiError ? e : new ApiError(0, 'unavailable', '');
      if (err.code === 'not_pending') await this.load(); // someone else decided meanwhile
      else this.error.set(err);
    } finally {
      this.busy.set(false);
      void this.pending.refresh();
    }
  }
}
