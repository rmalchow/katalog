import { Component, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, InstanceInfo, messageFor } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';

@Component({
  selector: 'kt-signup-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <div class="prose stack">
      <h1>Sign up</h1>
      @if (!open()) {
        <p>Sign-up is closed on this instance. <a routerLink="/signin">Sign in</a></p>
      } @else if (done()) {
        <p role="status">Check your inbox: we sent a link to verify your email address.</p>
      } @else {
        <form [formGroup]="form" (ngSubmit)="submit()" class="stack">
          <label>Handle
            <input formControlName="handle" autocomplete="username" required [attr.aria-invalid]="handleError() ? true : null" />
          </label>
          @if (handleError(); as m) { <p class="field-error">{{ m }}</p> }
          <label>Email <input type="email" formControlName="email" autocomplete="email" required /></label>
          <label>Password
            <input type="password" formControlName="password" autocomplete="new-password" required minlength="10" [attr.aria-invalid]="passwordError() ? true : null" />
          </label>
          @if (passwordError(); as m) { <p class="field-error">{{ m }}</p> }
          <kt-error-alert [error]="general()" />
          <p class="muted">Your handle is public. Who can see your profile can be changed in your account.</p>
          <div><button type="submit" [disabled]="busy()">Sign up</button></div>
        </form>
      }
    </div>
  `,
})
export class SignupPage {
  private readonly api = inject(ApiClient);
  private readonly info = inject(InstanceInfo);

  protected readonly form = inject(FormBuilder).nonNullable.group({
    handle: ['', Validators.required],
    email: ['', [Validators.required, Validators.email]],
    password: ['', [Validators.required, Validators.minLength(10)]],
  });
  protected readonly open = computed(() => {
    const i = this.info.instance();
    return !!i && i.passwordAuth && i.selfSignup;
  });
  protected readonly busy = signal(false);
  protected readonly done = signal(false);
  private readonly err = signal<ApiError | null>(null);
  protected readonly handleError = computed(() => this.fieldMessage(['invalid_handle', 'handle_taken']));
  protected readonly passwordError = computed(() => this.fieldMessage(['weak_password']));
  protected readonly general = computed(() => {
    const e = this.err();
    return e && !['invalid_handle', 'handle_taken', 'weak_password'].includes(e.code) ? e : null;
  });

  private fieldMessage(codes: string[]): string | null {
    const e = this.err();
    return e && codes.includes(e.code) ? messageFor(e) : null;
  }

  protected async submit(): Promise<void> {
    if (this.form.invalid) return this.form.markAllAsTouched();
    this.busy.set(true);
    this.err.set(null);
    try {
      await this.api.post('/api/v1/auth/signup', this.form.getRawValue());
      this.done.set(true);
    } catch (e) {
      this.err.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    } finally {
      this.busy.set(false);
    }
  }
}
