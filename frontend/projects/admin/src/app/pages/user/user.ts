import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import {
  ApiClient, ApiError, Action, Avatar, Confirm, DangerOp, DangerZone, ErrorAlert, Field, Page, Props, Section, Session,
  Status, USER_STATUS, formatDate, type AdminUser, type Role,
} from '@katalog/shared';
import { PendingCount } from '../../shell/pending-count';
import { PageTitle } from '../../title-strategy';

const TEXTS: Record<string, string> = {
  last_admin: 'This is the only active admin. Make someone else admin first.',
};

@Component({
  selector: 'kt-user-page',
  imports: [FormsModule, Action, Avatar, Confirm, DangerOp, DangerZone, ErrorAlert, Field, Page, Props, Section, Status],
  template: `
    @if (user(); as u) {
      <kt-page [heading]="'@' + u.handle" [lede]="u.displayName" [crumbs]="[{ label: 'Users', link: '/users' }]">
        <kt-avatar media size="l" [handle]="u.handle" />
        <kt-status badges [value]="u.status" [map]="userStatus" />
        @if (profileUrl(); as p) {
          <a actions ktAction icon="external" [href]="p" target="_blank" rel="noopener">Public profile</a>
        }
        <kt-props [items]="props()" />
        <kt-error-alert [error]="err()" />
        <kt-section heading="Sign-in methods" icon="key">
          <p>{{ methods() }}</p>
        </kt-section>
        @if (u.status === 'pending') {
          <kt-section heading="Approval" icon="check">
            <p>This account waits for an admin to let it in.</p>
            <div class="kit-form-actions">
              <button ktAction tone="primary" type="button" [disabled]="busy()" (click)="approve()">Approve</button>
              <kt-confirm label="Reject" [confirmLabel]="'Reject and delete account'" [busy]="busy()" (confirmed)="reject()" />
            </div>
          </kt-section>
        } @else {
          <kt-section heading="Role" icon="shield">
            <div class="kit-inline end">
              <kt-field label="Role">
                <select [ngModel]="role()" (ngModelChange)="role.set($event)">
                  <option value="user">user</option>
                  <option value="admin">admin</option>
                </select>
              </kt-field>
              @if (demoting()) {
                <kt-confirm label="Save role" confirmLabel="Remove my admin role" (confirmed)="patch({ role: role() })" />
              } @else {
                <button ktAction tone="primary" type="button" [busy]="busy()" [disabledReason]="role() === u.role ? 'The role is unchanged' : undefined" (click)="patch({ role: role() })">Save role</button>
              }
            </div>
            @if (demoting()) { <p class="muted">You are changing your own role: you will lose access to this app.</p> }
          </kt-section>
          <kt-danger-zone [name]="u.handle" entity="user">
            @if (u.status === 'active') {
              <kt-danger-op heading="Disable account" text="Signs the user out everywhere; they cannot sign in until enabled again.">
                <button ktAction tone="danger" type="button" [busy]="busy()" (click)="setStatus('disabled')">Disable account</button>
              </kt-danger-op>
            } @else {
              <kt-danger-op heading="Enable account" text="Lets the user sign in again.">
                <button ktAction type="button" [busy]="busy()" (click)="setStatus('active')">Enable account</button>
              </kt-danger-op>
            }
          </kt-danger-zone>
        }
      </kt-page>
    } @else {
      <kt-error-alert [error]="err()" />
    }
  `,
})
export class UserPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  private readonly pending = inject(PendingCount);
  private readonly title = inject(PageTitle);

  readonly id = input.required<string>();

  protected readonly user = signal<AdminUser | null>(null);
  protected readonly role = signal<Role>('user');
  protected readonly busy = signal(false);
  protected readonly err = signal<ApiError | null>(null);
  protected readonly methods = computed(() => {
    const u = this.user();
    return u ? [...(u.hasPassword ? ['password'] : []), ...u.providers].join(', ') || 'none' : '';
  });
  /** The public profile on this origin (admin-path): outside the base href, so a plain href. */
  protected readonly profileUrl = computed(() => {
    const u = this.user();
    return u ? `/${u.handle}` : null;
  });
  protected readonly demoting = computed(() => this.user()?.id === this.session.me()?.id && this.role() !== 'admin' && this.user()?.role === 'admin');
  protected readonly userStatus = USER_STATUS;
  protected readonly props = computed(() => {
    const u = this.user()!;
    return [
      { label: 'Email', value: u.email ? `${u.email} (${u.emailVerified ? 'verified' : 'not verified'})` : 'no email' },
      { label: 'Role', value: u.role },
      { label: 'Katas', value: String(u.katas) },
      { label: 'Attempts', value: String(u.attempts) },
      { label: 'Last seen', value: u.lastSeenAt ? formatDate(new Date(u.lastSeenAt), true) : 'not recently' },
      { label: 'Joined', value: formatDate(new Date(u.createdAt)) },
    ];
  });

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
    if (err.status === 404 && !this.user()) this.title.set('Not found');
    this.err.set(err.code in TEXTS ? new ApiError(err.status, err.code, TEXTS[err.code]) : err);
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
