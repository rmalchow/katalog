import { Component, inject, input, signal } from '@angular/core';
import { AbstractControl, FormBuilder, ReactiveFormsModule, ValidationErrors, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';

const same = (g: AbstractControl): ValidationErrors | null =>
  g.get('password')?.value === g.get('confirm')?.value ? null : { mismatch: true };

@Component({
  selector: 'kt-reset-password-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <div class="prose stack">
      <h1>Set your password</h1>
      @if (!token()) {
        @if (sent()) {
          <p role="status">If an account exists for this address, we sent a link.</p>
        } @else {
          <form [formGroup]="requestForm" (ngSubmit)="request()" class="stack">
            <label>Email <input type="email" formControlName="email" autocomplete="email" required /></label>
            <div><button type="submit">Send reset link</button></div>
          </form>
        }
      } @else if (done()) {
        <p role="status">Password set. Sign in with it.</p>
        <p><a class="button" routerLink="/signin">Sign in</a></p>
      } @else {
        <form [formGroup]="setForm" (ngSubmit)="confirm()" class="stack">
          <label>New password
            <input type="password" formControlName="password" autocomplete="new-password" required minlength="10" />
          </label>
          <label>Repeat new password
            <input type="password" formControlName="confirm" autocomplete="new-password" required />
          </label>
          @if (setForm.touched && setForm.hasError('mismatch')) { <p class="field-error">The passwords differ.</p> }
          <kt-error-alert [error]="error()" />
          @if (error()) { <p><a routerLink="/reset-password">Request a new link</a></p> }
          <div><button type="submit" [disabled]="busy()">Set password</button></div>
        </form>
      }
    </div>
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
