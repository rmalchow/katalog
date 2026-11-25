import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, ErrorAlert, InstanceInfo, safeReturnTo, Session, type Provider } from '@katalog/shared';
import { PageLocation } from './location';

@Component({
  selector: 'kt-signin-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <div class="prose stack">
      <h1>Sign in{{ name() ? ' to ' + name() : '' }}</h1>
      <kt-error-alert [error]="error()" />
      @if (failure(); as f) {
        <kt-error-alert [error]="f" />
        @if (f.code === 'email_unverified') {
          @if (resent()) {
            <p role="status">If the address belongs to an account, a new link is on its way.</p>
          } @else {
            <button type="button" class="secondary" (click)="resend()">Send a new link</button>
          }
        }
      }
      @if (passwordAuth()) {
        <form [formGroup]="form" (ngSubmit)="submit()" class="stack">
          <label>Email <input type="email" formControlName="email" autocomplete="username" required /></label>
          <label>Password <input type="password" formControlName="password" autocomplete="current-password" required /></label>
          <div class="cluster">
            <button type="submit" [disabled]="busy()">Sign in</button>
            <a routerLink="/reset-password">Forgot your password?</a>
          </div>
        </form>
      }
      @if (providers().length) {
        @if (passwordAuth()) { <p class="muted">or</p> }
        <div class="stack">
          @for (p of providers(); track p.id) {
            <a class="button secondary" [href]="startUrl(p)">Sign in with {{ p.name }}</a>
          }
        </div>
      }
      @if (selfSignup()) {
        <p>No account? <a routerLink="/signup">Sign up</a></p>
      }
    </div>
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
