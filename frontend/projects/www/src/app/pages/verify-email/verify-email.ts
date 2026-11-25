import { Component, inject, input, signal, type OnInit } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';

@Component({
  selector: 'kt-verify-email-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <div class="prose stack">
      <h1>Verify your email</h1>
      @switch (state()) {
        @case ('working') { <p role="status">Verifying…</p> }
        @case ('ok') {
          <p role="status">Your email address is verified.</p>
          <p><a class="button" routerLink="/signin">Sign in</a></p>
        }
        @default {
          @if (error(); as e) { <kt-error-alert [error]="e" /> }
          @if (sent()) {
            <p role="status">If the address belongs to an account, a new link is on its way.</p>
          } @else {
            <form [formGroup]="form" (ngSubmit)="resend()" class="stack">
              <label>Email <input type="email" formControlName="email" autocomplete="email" required /></label>
              <div><button type="submit">Send a new link</button></div>
            </form>
          }
        }
      }
    </div>
  `,
})
export class VerifyEmailPage implements OnInit {
  private readonly api = inject(ApiClient);
  readonly token = input<string>();

  protected readonly form = inject(FormBuilder).nonNullable.group({ email: ['', [Validators.required, Validators.email]] });
  protected readonly state = signal<'working' | 'ok' | 'resend'>('working');
  protected readonly error = signal<unknown>(null);
  protected readonly sent = signal(false);

  ngOnInit(): void {
    void this.verify(); // after the router has bound the token input
  }

  private async verify(): Promise<void> {
    const token = this.token();
    if (!token) return this.state.set('resend');
    try {
      await this.api.post('/api/v1/auth/verify', { token });
      this.state.set('ok');
    } catch (e) {
      this.error.set(e instanceof ApiError ? e : 'unavailable');
      this.state.set('resend');
    }
  }

  protected async resend(): Promise<void> {
    if (this.form.invalid) return this.form.markAllAsTouched();
    try {
      await this.api.post('/api/v1/auth/verify/resend', this.form.getRawValue());
    } catch {
      // neutral answer either way
    }
    this.sent.set(true);
  }
}
