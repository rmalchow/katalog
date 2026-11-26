import { Component, inject, input, signal } from '@angular/core';
import { AbstractControl, FormBuilder, ReactiveFormsModule, ValidationErrors, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Action, ApiClient, ApiError, ErrorAlert, Field, Section } from '@katalog/shared';

const same = (g: AbstractControl): ValidationErrors | null =>
  g.get('password')?.value === g.get('confirm')?.value ? null : { mismatch: true };

@Component({
  selector: 'kt-reset-password-page',
  imports: [ReactiveFormsModule, RouterLink, Action, ErrorAlert, Field, Section],
  template: `
    <kt-section heading="Set your password" headingLevel="1">
      @if (!token()) {
        @if (sent()) {
          <p role="status">If an account exists for this address, we sent a link.</p>
        } @else {
          <form [formGroup]="requestForm" (ngSubmit)="request()" class="kit-form">
            <kt-field label="Email" required><input type="email" formControlName="email" autocomplete="email" required /></kt-field>
            <button ktAction tone="primary" type="submit">Send reset link</button>
          </form>
        }
      } @else if (done()) {
        <p role="status">Password set. Sign in with it.</p>
        <a ktAction tone="primary" routerLink="/signin">Sign in</a>
      } @else {
        <form [formGroup]="setForm" (ngSubmit)="confirm()" class="kit-form">
          <kt-field label="New password" required>
            <input type="password" formControlName="password" autocomplete="new-password" required minlength="10" />
          </kt-field>
          <kt-field label="Repeat new password" [error]="setForm.touched && setForm.hasError('mismatch') ? 'The passwords differ.' : null" required>
            <input type="password" formControlName="confirm" autocomplete="new-password" required />
          </kt-field>
          <kt-error-alert [error]="error()" />
          @if (error()) { <p><a routerLink="/reset-password">Request a new link</a></p> }
          <button ktAction tone="primary" type="submit" [busy]="busy()">Set password</button>
        </form>
      }
    </kt-section>
  `,
})
export class ResetPasswordPage {
  private readonly api = inject(ApiClient);
  private readonly fb = inject(FormBuilder).nonNullable;
  readonly token = input<string>();

  protected readonly requestForm = this.fb.group({ email: ['', [Validators.required, Validators.email]] });
  protected readonly setForm = this.fb.group(
    { password: ['', [Validators.required, Validators.minLength(10)]], confirm: ['', Validators.required] },
    { validators: same },
  );
  protected readonly sent = signal(false);
  protected readonly done = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<unknown>(null);

  protected async request(): Promise<void> {
    if (this.requestForm.invalid) return this.requestForm.markAllAsTouched();
    try {
      await this.api.post('/api/v1/auth/password-reset', this.requestForm.getRawValue());
    } catch {
      // neutral answer either way
    }
    this.sent.set(true);
  }

  protected async confirm(): Promise<void> {
    if (this.setForm.invalid) return this.setForm.markAllAsTouched();
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.api.post('/api/v1/auth/password-reset/confirm', {
        token: this.token(),
        password: this.setForm.getRawValue().password,
      });
      this.done.set(true);
    } catch (e) {
      this.error.set(e instanceof ApiError ? e : 'unavailable');
    } finally {
      this.busy.set(false);
    }
  }
}
