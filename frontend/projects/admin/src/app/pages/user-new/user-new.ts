import { Component, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, ErrorAlert, InstanceInfo, messageFor, type AdminUser } from '@katalog/shared';

const FIELD_CODES = ['invalid_handle', 'handle_taken', 'bad_request'];

@Component({
  selector: 'kt-user-new-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <div class="stack">
      <h1>Invite user</h1>
      @if (!enabled()) {
        <p>
          Invitations let the invited person set a password, so they need password sign-in, which is turned off on this
          instance. <a routerLink="/settings">Settings</a>
        </p>
      } @else {
        @if (created(); as u) {
          <p role="status">
            Invitation sent to {{ u.email }}. The link is valid for 7 days.
            <a [routerLink]="['/users', u.id]">Open &#64;{{ u.handle }}</a>
          </p>
        }
        <form [formGroup]="form" (ngSubmit)="submit()" class="stack">
          <label>Handle
            <input formControlName="handle" autocomplete="off" required [attr.aria-invalid]="handleError() ? true : null" />
          </label>
          @if (handleError(); as m) { <p class="field-error">{{ m }}</p> }
          <label>Email
            <input type="email" formControlName="email" autocomplete="off" required [attr.aria-invalid]="emailError() ? true : null" />
          </label>
          @if (emailError(); as m) { <p class="field-error">{{ m }}</p> }
          <label>Role
            <select formControlName="role"><option value="user">user</option><option value="admin">admin</option></select>
          </label>
          <kt-error-alert [error]="general()" />
          <div><button type="submit" [disabled]="busy()">Send invitation</button></div>
        </form>
      }
    </div>
  `,
})
export class UserNewPage {
  private readonly api = inject(ApiClient);
  private readonly info = inject(InstanceInfo);

  protected readonly form = inject(FormBuilder).nonNullable.group({
    handle: ['', Validators.required],
    email: ['', [Validators.required, Validators.email]],
    role: ['user'],
  });
  protected readonly enabled = computed(() => !!this.info.instance()?.passwordAuth);
  protected readonly busy = signal(false);
  protected readonly created = signal<AdminUser | null>(null);
  private readonly err = signal<ApiError | null>(null);
  protected readonly handleError = computed(() => {
    const e = this.err();
    return e && ['invalid_handle', 'handle_taken'].includes(e.code) ? messageFor(e) : null;
  });
  protected readonly emailError = computed(() => {
    const e = this.err();
    return e?.code === 'bad_request' ? 'This email address is not valid.' : e?.code === 'email_taken' ? 'This email address is taken.' : null;
  });
  protected readonly general = computed(() => {
    const e = this.err();
    return e && ![...FIELD_CODES, 'email_taken'].includes(e.code) ? e : null;
  });

  protected async submit(): Promise<void> {
    if (this.form.invalid) return this.form.markAllAsTouched();
    this.busy.set(true);
    this.err.set(null);
    this.created.set(null);
    try {
      this.created.set(await this.api.post<AdminUser>('/api/v1/admin/users', this.form.getRawValue()));
      this.form.reset();
    } catch (e) {
      this.err.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    } finally {
      this.busy.set(false);
    }
  }
}
