import { Component, computed, effect, inject, input, signal, viewChild } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { ApiClient, ApiError, ConfirmDialog, ErrorAlert, InstanceInfo, Session, type AdminUser, type Role } from '@katalog/shared';
import { PendingCount } from '../../shell/pending-count';

const TEXTS: Record<string, string> = {
  last_admin: 'This is the only active admin. Make someone else admin first.',
};

@Component({
  selector: 'kt-user-page',
  imports: [DatePipe, FormsModule, ErrorAlert, ConfirmDialog],
  template: `
    @if (user(); as u) {
      <div class="stack">
        <div class="cluster">
          <h1>&#64;{{ u.handle }}@if (u.displayName) { · {{ u.displayName }} }</h1>
          @if (profileUrl(); as p) { <a [href]="p" target="_blank" rel="noopener">Public profile ↗</a> }
        </div>
        <p>
          {{ u.email ?? 'no email' }}@if (u.email) { ({{ u.emailVerified ? 'verified' : 'not verified' }}) }
          · joined {{ u.createdAt | date: 'yyyy-MM-dd' }}
        </p>
        <p>Sign-in methods: {{ methods() }}</p>
        <p>Status: {{ u.status }}</p>
        <kt-error-alert [error]="err()" />
        @if (u.status === 'pending') {
          <p class="cluster">
            <button type="button" [disabled]="busy()" (click)="approve()">Approve</button>
            <button type="button" class="danger" [disabled]="busy()" (click)="rejecting.open()">Reject</button>
            <span class="muted">Reject deletes the account.</span>
          </p>
        } @else {
          <p class="cluster">
            <label>Role
              <select [ngModel]="role()" (ngModelChange)="role.set($event)">
                <option value="user">user</option>
                <option value="admin">admin</option>
              </select>
            </label>
            <button type="button" [disabled]="busy() || role() === u.role" (click)="saveRole()">Save role</button>
          </p>
          <p class="cluster">
            @if (u.status === 'active') {
              <button type="button" class="danger" [disabled]="busy()" (click)="disabling.open()">Disable account</button>
              <span class="muted">Signs the user out everywhere.</span>
            } @else {
              <button type="button" [disabled]="busy()" (click)="setStatus('active')">Enable account</button>
            }
          </p>
        }
        <kt-confirm-dialog #rejecting heading="Reject this user?" confirmLabel="Reject" danger (confirmed)="reject()">
          Rejecting deletes the account of &#64;{{ u.handle }}. This cannot be undone.
        </kt-confirm-dialog>
        <kt-confirm-dialog #disabling heading="Disable this account?" confirmLabel="Disable" danger (confirmed)="setStatus('disabled')">
          &#64;{{ u.handle }} is signed out everywhere and cannot sign in until enabled again.
        </kt-confirm-dialog>
        <kt-confirm-dialog #demoting heading="Remove your own admin role?" confirmLabel="Save role" danger (confirmed)="patch({ role: role() })">
          You will lose access to this app.
        </kt-confirm-dialog>
      </div>
    } @else {
      <kt-error-alert [error]="err()" />
    }
  `,
})
export class UserPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  private readonly pending = inject(PendingCount);

  readonly id = input.required<string>();

  protected readonly user = signal<AdminUser | null>(null);
  protected readonly role = signal<Role>('user');
  protected readonly busy = signal(false);
  protected readonly err = signal<ApiError | null>(null);
  protected readonly methods = computed(() => {
    const u = this.user();
    return u ? [...(u.hasPassword ? ['password'] : []), ...u.providers].join(', ') || 'none' : '';
  });
  protected readonly profileUrl = computed(() => {
    const base = this.info.instance()?.urls.public;
    const u = this.user();
    return base && u ? `${base}/${u.handle}` : null;
  });
  private readonly demoting = viewChild<ConfirmDialog>('demoting');

  constructor() {
    effect(() => void this.load(this.id()));
  }

  private async load(id: string): Promise<void> {
    this.err.set(null);
    try {
      this.set(await this.api.get<AdminUser>(`/api/v1/admin/users/${id}`));
    } catch (e) {
      this.fail(e);
    }
  }

  private set(u: AdminUser): void {
    this.user.set(u);
    this.role.set(u.role);
  }

  private fail(e: unknown): void {
    const err = e instanceof ApiError ? e : new ApiError(0, 'unavailable', '');
    this.err.set(err.code in TEXTS ? new ApiError(err.status, err.code, TEXTS[err.code]) : err);
  }

  protected saveRole(): void {
    if (this.user()!.id === this.session.me()?.id && this.role() !== 'admin') this.demoting()!.open();
    else void this.patch({ role: this.role() });
  }

  protected setStatus(status: 'active' | 'disabled'): Promise<void> {
    return this.patch({ status });
  }

  protected async patch(body: { role?: Role; status?: string }): Promise<void> {
    await this.run(async () => this.set(await this.api.patch<AdminUser>(`/api/v1/admin/users/${this.id()}`, body)));
  }

  protected async approve(): Promise<void> {
    await this.run(async () => {
      await this.api.post(`/api/v1/admin/users/${this.id()}/approve`);
      await this.load(this.id());
    });
    void this.pending.refresh();
  }

  protected async reject(): Promise<void> {
    await this.run(async () => {
      await this.api.post(`/api/v1/admin/users/${this.id()}/reject`);
      await this.router.navigateByUrl('/approvals');
    });
    void this.pending.refresh();
  }

  private async run(f: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.err.set(null);
    try {
      await f();
    } catch (e) {
      this.fail(e);
      if (this.err()?.code === 'not_pending') await this.load(this.id()); // decided elsewhere: show the current state
    } finally {
      this.busy.set(false);
    }
  }
}
