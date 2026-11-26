import { Component, computed, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Action, ApiClient, ApiError, ErrorAlert, Field, InstanceInfo, Section, messageFor } from '@katalog/shared';

@Component({
  selector: 'kt-signup-page',
  imports: [ReactiveFormsModule, RouterLink, Action, ErrorAlert, Field, Section],
  template: `
    <kt-section heading="Sign up" headingLevel="1">
      @if (!open()) {
        <p>Sign-up is closed on this instance. <a routerLink="/signin">Sign in</a></p>
      } @else if (done()) {
        <p role="status">Check your inbox: we sent a link to verify your email address.</p>
      } @else {
        <form [formGroup]="form" (ngSubmit)="submit()" class="kit-form">
          <kt-field label="Handle" [error]="handleError()" required>
            <input formControlName="handle" autocomplete="username" required />
          </kt-field>
          <kt-field label="Email" required><input type="email" formControlName="email" autocomplete="email" required /></kt-field>
          <kt-field label="Password" [error]="passwordError()" required>
            <input type="password" formControlName="password" autocomplete="new-password" required minlength="10" />
          </kt-field>
          <kt-error-alert [error]="general()" />
          <p class="muted">Your handle is public. Who can see your profile can be changed in your account.</p>
          <button ktAction tone="primary" type="submit" [busy]="busy()">Sign up</button>
        </form>
      }
    </kt-section>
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
