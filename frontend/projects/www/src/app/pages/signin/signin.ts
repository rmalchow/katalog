import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { Action, ApiClient, ApiError, ErrorAlert, Field, InstanceInfo, Section, safeReturnTo, Session, type Provider } from '@katalog/shared';
import { PageLocation } from './location';

@Component({
  selector: 'kt-signin-page',
  imports: [ReactiveFormsModule, RouterLink, Action, ErrorAlert, Field, Section],
  template: `
    <kt-section [heading]="'Sign in' + (name() ? ' to ' + name() : '')" headingLevel="1">
      <div class="kit-form">
        <kt-error-alert [error]="error()" />
        @if (failure(); as f) {
          <kt-error-alert [error]="f" />
          @if (f.code === 'email_unverified') {
            @if (resent()) {
              <p role="status">If the address belongs to an account, a new link is on its way.</p>
            } @else {
              <button ktAction type="button" (click)="resend()">Send a new link</button>
            }
          }
        }
        @if (passwordAuth()) {
          <form [formGroup]="form" (ngSubmit)="submit()" class="kit-form">
            <kt-field label="Email" required><input type="email" formControlName="email" autocomplete="username" required /></kt-field>
            <kt-field label="Password" required><input type="password" formControlName="password" autocomplete="current-password" required /></kt-field>
            <button ktAction tone="primary" type="submit" [busy]="busy()">Sign in</button>
            <a routerLink="/reset-password">Forgot your password?</a>
          </form>
        }
        @if (providers().length) {
          @if (passwordAuth()) { <p class="or" role="separator">or</p> }
          @for (p of providers(); track p.id) {
            <a ktAction icon="key" [href]="startUrl(p)">Sign in with {{ p.name }}</a>
          }
        }
        @if (selfSignup()) {
          <p>No account? <a routerLink="/signup">Sign up</a></p>
        }
      </div>
    </kt-section>
  `,
  styles: `
    /* A centred rule with "or" on it, closer to its neighbours than the form's gap. */
    .or { display: flex; align-items: center; gap: var(--space-3); margin: calc(-1 * var(--space-2)) 0; color: var(--color-text-muted); font-size: var(--font-size-s); }
    .or::before, .or::after { content: ''; flex: 1; border-top: 1px solid var(--color-border); }
  `,
})
export class SigninPage {
  private readonly api = inject(ApiClient);
  private readonly info = inject(InstanceInfo);
  private readonly session = inject(Session);
  private readonly location = inject(PageLocation);

  readonly returnTo = input<string>();
  readonly error = input<string>();

  protected readonly form = inject(FormBuilder).nonNullable.group({
    email: ['', [Validators.required, Validators.email]],
    password: ['', Validators.required],
  });
  protected readonly name = computed(() => this.info.instance()?.name ?? '');
  private readonly adminUrl = computed(() => this.info.instance()?.urls?.admin ?? null);
  protected readonly passwordAuth = computed(() => this.info.instance()?.passwordAuth === true);
  protected readonly selfSignup = computed(() => this.info.instance()?.selfSignup === true);
  protected readonly providers = signal<Provider[]>([]);
  protected readonly failure = signal<ApiError | null>(null);
  protected readonly busy = signal(false);
  protected readonly resent = signal(false);

  constructor() {
    this.info.providers().then((p) => this.providers.set(p), () => undefined); // no providers on failure
    effect(() => {
      if (this.session.me() && !this.error()) this.location.assign(safeReturnTo(this.returnTo(), this.adminUrl()));
    });
  }

  protected startUrl(p: Provider): string {
    return `/api/v1/auth/oidc/${encodeURIComponent(p.id)}/start?returnTo=${encodeURIComponent(this.returnTo() ?? '/')}`;
  }

  protected async submit(): Promise<void> {
    if (this.form.invalid) return this.form.markAllAsTouched();
    this.busy.set(true);
    this.failure.set(null);
    this.resent.set(false);
    try {
      await this.api.post('/api/v1/auth/login', this.form.getRawValue());
      this.location.assign(safeReturnTo(this.returnTo(), this.adminUrl()));
    } catch (e) {
      this.failure.set(e instanceof ApiError ? e : new ApiError(0, 'unavailable', ''));
    } finally {
      this.busy.set(false);
    }
  }

  protected async resend(): Promise<void> {
    try {
      await this.api.post('/api/v1/auth/verify/resend', { email: this.form.getRawValue().email });
    } catch {
      // the api answers 202 always; any failure is not worth more than the same neutral sentence
    }
    this.resent.set(true);
  }
}
